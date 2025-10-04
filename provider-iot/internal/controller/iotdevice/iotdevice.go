/*
Copyright 2022 The Crossplane Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

//added
//+kubebuilder:rbac:groups=iot.iotprovider.crossplane.io,resources=experiments,verbs=list;get;watch

package iotdevice

import (
	"bytes"
	"context"
	"fmt"
	//"sync"
	"time"

	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"

	// Standard k8s library
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	// Crossplane
	"github.com/crossplane/crossplane-runtime/pkg/connection"
	"github.com/crossplane/crossplane-runtime/pkg/controller"
	"github.com/crossplane/crossplane-runtime/pkg/event"
	"github.com/crossplane/crossplane-runtime/pkg/meta"
	"github.com/crossplane/crossplane-runtime/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/pkg/resource"

	xpv1 "github.com/crossplane/crossplane-runtime/apis/common/v1"

	"github.com/crossplane/provider-iotprovider/apis/iot/v1alpha1"
	apisv1alpha1 "github.com/crossplane/provider-iotprovider/apis/v1alpha1"
	"github.com/crossplane/provider-iotprovider/internal/features"

	// Docker

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	dockerclient "github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

const (
	errNotIoTDevice = "managed resource is not a IoTDevice custom resource"
	errTrackPCUsage = "cannot track ProviderConfig usage"
	errGetPC        = "cannot get ProviderConfig"
	errGetCreds     = "cannot get credentials"

	errNewClient = "cannot create new Service"

	// docker errors
	errDockerConnect = "failed to connect to Docker"
)

// A NoOpService does nothing.
type NoOpService struct{}

var (
	newNoOpService = func(_ []byte) (interface{}, error) { return &NoOpService{}, nil }
)

// Setup adds a controller that reconciles IoTDevice managed resources.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	name := managed.ControllerName(v1alpha1.IoTDeviceGroupKind)

	cps := []managed.ConnectionPublisher{managed.NewAPISecretPublisher(mgr.GetClient(), mgr.GetScheme())}
	if o.Features.Enabled(features.EnableAlphaExternalSecretStores) {
		cps = append(cps, connection.NewDetailsManager(mgr.GetClient(), apisv1alpha1.StoreConfigGroupVersionKind))
	}

	r := managed.NewReconciler(mgr,
		resource.ManagedKind(v1alpha1.IoTDeviceGroupVersionKind),
		managed.WithExternalConnecter(&connector{
			kube:         mgr.GetClient(),
			usage:        resource.NewProviderConfigUsageTracker(mgr.GetClient(), &apisv1alpha1.ProviderConfigUsage{}),
			newServiceFn: newNoOpService,

			newDocker: func() (*dockerclient.Client, error) {
				return dockerclient.NewClientWithOpts(dockerclient.FromEnv)
			},
		}),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		managed.WithPollInterval(o.PollInterval),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))),
		managed.WithConnectionPublishers(cps...))

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(&v1alpha1.IoTDevice{}).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

// A connector is expected to produce an ExternalClient when its Connect method
// is called.
type connector struct {
	kube  client.Client
	usage resource.Tracker

	// docker client connection
	newDocker func() (*dockerclient.Client, error)

	newServiceFn func(creds []byte) (interface{}, error)
}

/* functions NOT USED */
func createContainer(ctx context.Context, cli *dockerclient.Client, idx int) string {
	start := time.Now()

	resp, err := cli.ContainerCreate(
		ctx,
		&container.Config{
			Image: "nginx:latest",
			Cmd:   []string{"sleep", "60"},
		},
		nil, nil, nil, "",
	)
	if err != nil {
		fmt.Printf("[Container %d] Error creating: %v\n", idx, err)
		return ""
	}

	if err := cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		fmt.Printf("[Container %d] Errore start: %v\n", idx, err)
		return ""
	}

	elapsed := time.Since(start)
	fmt.Printf("[Container %d] Created and started: %s (time: %v)\n", idx, resp.ID[:12], elapsed)

	return resp.ID
}

func removeContainer(ctx context.Context, cli *dockerclient.Client, id string) {
	start := time.Now()

	if err := cli.ContainerRemove(ctx, id, container.RemoveOptions{
		Force: true,
	}); err != nil {
		fmt.Printf("[Container %s] Error deleting: %v\n", id[:12], err)
		return
	}

	elapsed := time.Since(start)
	fmt.Printf("[Container %s] Deleted (time: %v)\n", id[:12], elapsed)
}


/* functions */

// Connect typically produces an ExternalClient by:
// 1. Tracking that the managed resource is using a ProviderConfig.
// 2. Getting the managed resource's ProviderConfig.
// 3. Getting the credentials specified by the ProviderConfig.
// 4. Using the credentials to form a client.
func (c *connector) Connect(ctx context.Context, mg resource.Managed) (managed.ExternalClient, error) {
	cr, ok := mg.(*v1alpha1.IoTDevice)
	if !ok {
		return nil, errors.New(errNotIoTDevice)
	}

	if err := c.usage.Track(ctx, mg); err != nil {
		return nil, errors.Wrap(err, errTrackPCUsage)
	}

	pc := &apisv1alpha1.ProviderConfig{}
	if err := c.kube.Get(ctx, types.NamespacedName{Name: cr.GetProviderConfigReference().Name}, pc); err != nil {
		return nil, errors.Wrap(err, errGetPC)
	}

	cd := pc.Spec.Credentials
	data, err := resource.CommonCredentialExtractor(ctx, cd.Source, c.kube, cd.CommonCredentialSelectors)
	if err != nil {
		return nil, errors.Wrap(err, errGetCreds)
	}

	svc, err := c.newServiceFn(data)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	// Fallback: trova un IP raggiungibile
	reachableIP, err := c.findReachableDevice(ctx, cr)
	if err != nil {
		return nil, errors.Wrap(err, "no reachable IoTDevice found")
	}
	cr.Spec.ForProvider.IP = reachableIP


	// Takes the configuration for Docker from the Specs
	dockerPort := cr.Spec.ForProvider.DockerPort

	// If it's not defined, use the default docker port (2375)
	if dockerPort == 0 {
		dockerPort = 2375
	}
	dockerHost := fmt.Sprintf("tcp://%s:%d", cr.Spec.ForProvider.IP, dockerPort)

	// Create a new docker client with the specified host
	dcli, err := dockerclient.NewClientWithOpts(dockerclient.WithHost(dockerHost))
	if err != nil {
		return nil, errors.Wrap(err, errDockerConnect)
	}

	return &external{
		service: svc,

		kube: c.kube,

		// docker client
		docker: dcli,
	}, nil
}

// An ExternalClient observes, then either creates, updates, or deletes an
// external resource to ensure it reflects the managed resource's desired state.
type external struct {
	// A 'client' used to connect to the external resource API. In practice this
	// would be something like an AWS SDK client.
	service interface{}
	kube    client.Client

	// A 'client' used to connect to the external resource API
	docker *dockerclient.Client
}

func (c *external) Observe(ctx context.Context, mg resource.Managed) (managed.ExternalObservation, error) {
	cr, ok := mg.(*v1alpha1.IoTDevice)
	if !ok {
		return managed.ExternalObservation{}, errors.New(errNotIoTDevice)
	}

	// Debugging ************************************************

	fmt.Printf("\n\nObserving IoTDevice: %s\n", cr.GetName())

	if _, err := c.docker.Ping(ctx); err != nil {
		fmt.Printf("Docker client ping failed: %v\n", err)
		//_, _ = c.relocateIfNeeded(ctx, cr)

	} else {
		fmt.Println("Docker client ping successful!")
	}

	// ***********************************************************

	// The external name is intended as the containerId on the IoTDevice
	// At default, it is equals to the resource name
	containerID := meta.GetExternalName(cr)

	if containerID == "" || containerID == cr.GetName() {

		// it means the resource has not been created yet
		return managed.ExternalObservation{
			ResourceExists: false,
		}, nil

	}

	// Verify if the container exists
	containerInfo, err := c.docker.ContainerInspect(ctx, containerID)
	if err != nil {
		if dockerclient.IsErrNotFound(err) {
			return managed.ExternalObservation{
				ResourceExists: false,
			}, nil
		}
		return managed.ExternalObservation{}, errors.Wrap(err, "failed to inspect container")
	}

	// Container Observation ***************************************
	// Check the effective container state
	var isRunning bool

	if containerInfo.State != nil {

		// Get the container status
		status := containerInfo.State.Status

		// The container is running
		if status == "running" {
			isRunning = true

			// The resource is AVAILABLE
			cr.SetConditions(xpv1.Available())

			// The container is in a "transition" state
		} else if status == "restarting" || status == "paused" || status == "removing" {

			// The resource is UNAVAILABLE
			cr.SetConditions(xpv1.Unavailable().WithMessage(fmt.Sprintf("Container status: %s", status)))

			// The container is stopped or dead, need to reconcile
		} else if status == "exited" || status == "dead" {

			// * TEST SECTION *
			start := time.Now()
			// * END TEST *

			// Debugging
			fmt.Printf("Container %s exited with code %d. Restarting...\n", containerID, containerInfo.State.ExitCode)

			// Restarts the container
			if err := c.docker.ContainerRestart(ctx, containerID, container.StopOptions{}); err != nil {
				return managed.ExternalObservation{}, errors.Wrap(err, "failed to restart container")
			}

			// * TEST SECTION *
			elapsed := time.Since(start)
			fmt.Printf("\n\n--------------\nContainer restarted in %s\n--------------\n\n", elapsed)
			// * END TEST *

			// The resource is UNAVAILABLE
			cr.SetConditions(xpv1.Unavailable().WithMessage(fmt.Sprintf("Container status: %s", status)))
		}
	}

	// Definitely set the availability status according to the "running" status
	if isRunning {
		cr.SetConditions(xpv1.Available())
	} else {
		cr.SetConditions(xpv1.Unavailable().WithMessage("Container is not running"))
	}

	// **************************************************************************************

	return managed.ExternalObservation{
		// Return false when the external resource does not exist. This lets
		// the managed resource reconciler know that it needs to call Create to
		// (re)create the resource, or that it has successfully been deleted.
		ResourceExists: true,

		// Return false when the external resource exists, but it not up to date
		// with the desired managed resource state. This lets the managed
		// resource reconciler know that it needs to call Update.
		ResourceUpToDate: true,

		// Return any details that may be required to connect to the external
		// resource. These will be stored as the connection secret.
		ConnectionDetails: managed.ConnectionDetails{},
	}, nil
}

func (c *external) Create(ctx context.Context, mg resource.Managed) (managed.ExternalCreation, error) {
	cr, ok := mg.(*v1alpha1.IoTDevice)
	if !ok {
		return managed.ExternalCreation{}, errors.New(errNotIoTDevice)
	}

	// Debugging ****************************************************************

	fmt.Printf("\nCreating IoTDevce:\n")
	fmt.Printf("  Name: %s\n", cr.GetName())
	fmt.Printf("  Ip: %s\n", cr.Spec.ForProvider.IP)
	fmt.Printf("  Labels:\n")
	for key, value := range cr.Spec.ForProvider.Labels {
		fmt.Printf("    %s: %s\n", key, value)
	}
	fmt.Println()

	// **************************************************************************

	// Take the container ID from the Experiment CRD
	// Take the experiment name from the namespace

	var expList v1alpha1.ExperimentList
	if err := c.kube.List(
		ctx, &expList,
		client.MatchingFields{"spec.forProvider.namespace": cr.GetNamespace()},
	); err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "failed to list Experiments")
	}

	if len(expList.Items) == 0 {
		cr.SetConditions(xpv1.Unavailable().WithMessage("Experiment not found"))
		return managed.ExternalCreation{}, errors.New("no Experiment found in namespace")
	} else {
		fmt.Printf("Found %d Experiments in namespace %s\n", len(expList.Items), cr.GetNamespace())
	}

	// For now, takes only the first experiment in the namespace

	exp := expList.Items[0]

	// Create the IoTDevice container *******************************************

	cr.SetConditions(xpv1.Creating())

	// Setting environment variables

	var envVars []string
	for key, value := range exp.Spec.ForProvider.Env {
		envVars = append(envVars, fmt.Sprintf("%s=%s", key, value))
	}

	// Port configuration *******************************************************

	portBindings := nat.PortMap{}
	exposedPorts := nat.PortSet{}

	for _, port := range exp.Spec.ForProvider.Ports {
		containerPort := nat.Port(fmt.Sprintf("%d/tcp", port.ContainerPort))
		hostPort := fmt.Sprintf("%d", port.HostPort)

		exposedPorts[containerPort] = struct{}{}
		portBindings[containerPort] = []nat.PortBinding{
			{
				HostIP:   "0.0.0.0",
				HostPort: hostPort,
			},
		}
	}

	// Image configuration *******************************************************

	// * TEST SECTION *
	start := time.Now()
	// * END TEST *

	// Check if the image exists locally
	_, err := c.docker.ImageInspect(ctx, exp.Spec.ForProvider.Image)
	if err != nil {
		if !dockerclient.IsErrNotFound(err) {
			return managed.ExternalCreation{}, errors.Wrap(err, "failed to inspect local image")
		}

		// Set the state of the resource to "ImagePulling"
		cr.SetConditions(xpv1.Creating().WithMessage("ImagePulling"))

		reader, err := c.docker.ImagePull(ctx, exp.Spec.ForProvider.Image, image.PullOptions{})
		if err != nil {
			return managed.ExternalCreation{}, errors.Wrapf(err, "failed to pull image %s", exp.Spec.ForProvider.Image)
		}
		defer reader.Close()

		// Wait for pull to complete by reading the stream
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(reader); err != nil {
			return managed.ExternalCreation{}, errors.Wrap(err, "failed to read pull progress")
		}
	}

	// Container configuration ****************************************************
	cfg := &container.Config{
		Image:        exp.Spec.ForProvider.Image,
		Cmd:          exp.Spec.ForProvider.Command,
		Env:          envVars,
		ExposedPorts: exposedPorts,
	}

	hostCfg := &container.HostConfig{
		PortBindings: portBindings,
	}

	if exp.Spec.ForProvider.NetworkMode != "" {
		hostCfg.NetworkMode = container.NetworkMode(exp.Spec.ForProvider.NetworkMode)
	}

	// Container creation **********************************************************

	// the name must be unique. It is the "composition" of all the specific
	// parameters
	containerName := fmt.Sprintf("%s-%s-%s", cr.GetName(), exp.GetName(), cr.GetUID())
	resp, err := c.docker.ContainerCreate(ctx, cfg, hostCfg, nil, nil, containerName)
	if err != nil {
		cr.SetConditions(xpv1.ReconcileError(errors.Wrap(err, "failed to create container")))
		return managed.ExternalCreation{}, errors.Wrap(err, "failed to create container")
	}

	// Container start
	if err := c.docker.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		cr.SetConditions(xpv1.ReconcileError(errors.Wrap(err, "failed to start container")))
		return managed.ExternalCreation{}, errors.Wrap(err, "failed to start container")
	}

	// * TEST SECTION *
	elapsed := time.Since(start)
	fmt.Printf("\n\n--------------\nProvisioning completed in %s\n--------------\n\n", elapsed)
	// * END TEST *

	// External name set ***********************************************************

	// Set the external name of the resource as the container ID
	meta.SetExternalName(cr, resp.ID)

	// Custom Resources Creation ***************************************************

	// Service Definition
	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Spec.ForProvider.Name,
			Namespace: "monitoring",
			Labels: map[string]string{
				"app": "iot-metrics",
			},
		},
		Spec: corev1.ServiceSpec{
			Ports: []corev1.ServicePort{
				{
					Name:       "metrics",
					Port:       9090,
					TargetPort: intstr.FromInt(9090),
				},
			},
		},
	}

	// Endpoints definition
	endpoints := &corev1.Endpoints{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Spec.ForProvider.Name,
			Namespace: "monitoring",
		},
		Subsets: []corev1.EndpointSubset{
			{
				Addresses: []corev1.EndpointAddress{
					{
						IP: cr.Spec.ForProvider.IP,
					},
				},
				Ports: []corev1.EndpointPort{
					{
						Name:     "metrics",
						Port:     9090,
						Protocol: corev1.ProtocolTCP,
					},
				},
			},
		},
	}

	// Creation
	if err := c.kube.Create(ctx, service); err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "failed to create Service for IoTDevice")
	}

	if err := c.kube.Create(ctx, endpoints); err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "failed to create Endpoints for IoTDevice")
	}

	fmt.Println("Service and Endpoints created successfully")

	// *****************************************************************************

	return managed.ExternalCreation{
		// Optionally return any details that may be required to connect to the
		// external resource. These will be stored as the connection secret.
		ConnectionDetails: managed.ConnectionDetails{
			"containerID": []byte(resp.ID),
		},
	}, nil
}

func (c *external) Update(ctx context.Context, mg resource.Managed) (managed.ExternalUpdate, error) {
	cr, ok := mg.(*v1alpha1.IoTDevice)
	if !ok {
		return managed.ExternalUpdate{}, errors.New(errNotIoTDevice)
	}

	fmt.Printf("Updating: %+v", cr)

	if _, err := c.Delete(ctx, cr); err != nil {
		return managed.ExternalUpdate{}, err
	}

	if _, err := c.Create(ctx, cr); err != nil {
		return managed.ExternalUpdate{}, err
	}

	return managed.ExternalUpdate{
		// Optionally return any details that may be required to connect to the
		// external resource. These will be stored as the connection secret.
		ConnectionDetails: managed.ConnectionDetails{},
	}, nil
}

func (c *external) Delete(ctx context.Context, mg resource.Managed) (managed.ExternalDelete, error) {
	cr, ok := mg.(*v1alpha1.IoTDevice)
	if !ok {
		return managed.ExternalDelete{}, errors.New(errNotIoTDevice)
	}

	fmt.Printf("\n\nUIEWFUGOFEOQAEWUFB ELIMINADOOOOOO IoTDevice: %s\n", cr.GetName())

	// Setting deleting condition
	cr.SetConditions(xpv1.Deleting())

	// Clean up Container ************************************************************

	// Taking the container ID from the CRD
	id := meta.GetExternalName(cr)

	// Stopping the container
	timeout := 10 * time.Second
	timeoutSeconds := int(timeout.Seconds())

	start := time.Now() 
	if err := c.docker.ContainerStop(ctx, id, container.StopOptions{Timeout: &timeoutSeconds}); err != nil {


		// Container not found
		if !dockerclient.IsErrNotFound(err) {
			return managed.ExternalDelete{}, errors.Wrap(err, "cannot stop container")
		}
	}

	// Cleaning up the container
	if err := c.docker.ContainerRemove(ctx, id, container.RemoveOptions{Force: true}); err != nil {	

		// Container not found
		if !dockerclient.IsErrNotFound(err) {
			return managed.ExternalDelete{}, errors.Wrap(err, "cannot stop container")
		}
	}

	// Remove finalizer from the IoTDevice CRD
	// This is the only way I found to avoid the finalizer blocking the deletion
	cr.SetFinalizers(nil)
	if err := c.kube.Update(ctx, cr); err != nil {
		return managed.ExternalDelete{}, errors.Wrap(err, "failed to remove finalizer from iotdevice")
	}

	elapsed := time.Since(start) // differenza tra i due istanti 

	// Monitoring Resources deleting *************************************************************

	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Spec.ForProvider.Name,
			Namespace: "monitoring",
		},
	}

	endpoints := &corev1.Endpoints{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cr.Spec.ForProvider.Name,
			Namespace: "monitoring",
		},
	}

	if err := c.kube.Delete(ctx, service); err != nil && !apierrors.IsNotFound(err) {
		return managed.ExternalDelete{}, errors.Wrap(err, "failed to delete Service")
	}

	if err := c.kube.Delete(ctx, endpoints); err != nil && !apierrors.IsNotFound(err) {
		return managed.ExternalDelete{}, errors.Wrap(err, "failed to delete Service")
	}

	fmt.Printf("Deleted Service and Endpoints: %s\n", cr.Spec.ForProvider.Name)

	// *******************************************************************************************

	return managed.ExternalDelete{}, nil
}

func (c *external) Disconnect(ctx context.Context) error {
	return nil
}
