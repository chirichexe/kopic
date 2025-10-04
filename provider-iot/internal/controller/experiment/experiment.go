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

package experiment

import (
	"context"
	"fmt"

	"github.com/pkg/errors"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/crossplane/crossplane-runtime/pkg/connection"
	"github.com/crossplane/crossplane-runtime/pkg/controller"
	"github.com/crossplane/crossplane-runtime/pkg/event"
	"github.com/crossplane/crossplane-runtime/pkg/ratelimiter"
	"github.com/crossplane/crossplane-runtime/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/pkg/resource"

	xpv1 "github.com/crossplane/crossplane-runtime/apis/common/v1"

	"github.com/crossplane/provider-iotprovider/apis/iot/v1alpha1"
	apisv1alpha1 "github.com/crossplane/provider-iotprovider/apis/v1alpha1"
	"github.com/crossplane/provider-iotprovider/internal/features"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	// dynamic client import
	"k8s.io/client-go/dynamic"

	//metrics import
	mymetrics "github.com/crossplane/provider-iotprovider/metrics"
)

const (
	errNotExperiment = "managed resource is not a Experiment custom resource"
	errTrackPCUsage  = "cannot track ProviderConfig usage"
	errGetPC         = "cannot get ProviderConfig"
	errGetCreds      = "cannot get credentials"

	errNewClient = "cannot create new Service"
)


// A NoOpService does nothing.
type NoOpService struct{}

var (
	newNoOpService = func(_ []byte) (interface{}, error) { return &NoOpService{}, nil }
)

// Setup adds a controller that reconciles Experiment managed resources.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	name := managed.ControllerName(v1alpha1.ExperimentGroupKind)

	cps := []managed.ConnectionPublisher{managed.NewAPISecretPublisher(mgr.GetClient(), mgr.GetScheme())}
	if o.Features.Enabled(features.EnableAlphaExternalSecretStores) {
		cps = append(cps, connection.NewDetailsManager(mgr.GetClient(), apisv1alpha1.StoreConfigGroupVersionKind))
	}

	r := managed.NewReconciler(mgr,
		resource.ManagedKind(v1alpha1.ExperimentGroupVersionKind),
		managed.WithExternalConnecter(&connector{
			kube:         mgr.GetClient(),
			usage:        resource.NewProviderConfigUsageTracker(mgr.GetClient(), &apisv1alpha1.ProviderConfigUsage{}),
			newServiceFn: newNoOpService}),
		managed.WithLogger(o.Logger.WithValues("controller", name)),
		managed.WithPollInterval(o.PollInterval),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorderFor(name))),
		managed.WithConnectionPublishers(cps...))

	// Add index for namespace field
	if err := mgr.GetFieldIndexer().IndexField(context.Background(), &v1alpha1.Experiment{}, "spec.forProvider.namespace", func(rawObj client.Object) []string {
		exp := rawObj.(*v1alpha1.Experiment)
		return []string{exp.Spec.ForProvider.Namespace}
	}); err != nil {
		panic(err)
	}

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o.ForControllerRuntime()).
		WithEventFilter(resource.DesiredStateChanged()).
		For(&v1alpha1.Experiment{}).
		Complete(ratelimiter.NewReconciler(name, r, o.GlobalRateLimiter))
}

// A connector is expected to produce an ExternalClient when its Connect method
// is called.
type connector struct {
	kube         client.Client
	usage        resource.Tracker
	newServiceFn func(creds []byte) (interface{}, error)
}

// Connect typically produces an ExternalClient by:
// 1. Tracking that the managed resource is using a ProviderConfig.
// 2. Getting the managed resource's ProviderConfig.
// 3. Getting the credentials specified by the ProviderConfig.
// 4. Using the credentials to form a client.
func (c *connector) Connect(ctx context.Context, mg resource.Managed) (managed.ExternalClient, error) {
	cr, ok := mg.(*v1alpha1.Experiment)
	if !ok {
		return nil, errors.New(errNotExperiment)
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

	// dynamic client creation
	dynClient, err := dynamic.NewForConfig(ctrl.GetConfigOrDie())
	if err != nil {
		return nil, errors.Wrap(err, "cannot create dynamic client")
	}

	// Debugging ************************************************

	fmt.Printf("\nCreating Experiment:\n")
	fmt.Printf("  Name: %s\n", cr.GetName())
	fmt.Printf("  Namespace: %s\n", cr.Spec.ForProvider.Namespace)
	fmt.Printf("  Target Labels:\n")
	for key, value := range cr.Spec.ForProvider.TargetLabels {
		fmt.Printf("    %s: %s\n", key, value)
	}
	fmt.Println()

	// **********************************************************

	svc, err := c.newServiceFn(data)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	return &external{
		service: svc,
		kube:    c.kube,
		dyn:     dynClient,
	}, nil
}

// An ExternalClient observes, then either creates, updates, or deletes an
// external resource to ensure it reflects the managed resource's desired state.
type external struct {
	// A 'client' used to connect to the external resource API. In practice this
	// would be something like an AWS SDK client.
	service interface{}

	// A 'client' used to connect to the Kubernetes API.
	kube client.Client

	dyn dynamic.Interface // dynamic client
}

func (c *external) Observe(ctx context.Context, mg resource.Managed) (managed.ExternalObservation, error) {
	cr, ok := mg.(*v1alpha1.Experiment)
	if !ok {
		return managed.ExternalObservation{}, errors.New(errNotExperiment)
	}

	fmt.Printf("\n\nObserving Experiment: %s\n\n", cr.Spec.ForProvider.Name)

	// Namespace checking ***************************************

	ns := &corev1.Namespace{}
	err := c.kube.Get(ctx, types.NamespacedName{Name: cr.Spec.ForProvider.Namespace}, ns)
	if apierrors.IsNotFound(err) {

		// The namespace does not exist, so we can return
		// ResourceExists: false, and the controller will
		// call the Create method to create it

		return managed.ExternalObservation{
			ResourceExists: false,
		}, nil
	}

	// IotDevice list *******************************************

	iotDeviceGVR := schema.GroupVersionResource{
		Group:    "iot.iotprovider.crossplane.io",
		Version:  "v1alpha1",
		Resource: "iotdevices",
	}

	// List IotDevices
	iotDevices, err := c.dyn.Resource(iotDeviceGVR).Namespace(cr.Spec.ForProvider.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(err, "cannot list IoTDevices")
	}

	fmt.Printf("\nFound %d IoTDevices\n", len(iotDevices.Items))

	// Loop on IoTDevices on the namespace and
	// check if the labels match
	for _, device := range iotDevices.Items {
		labels := device.GetLabels()
		match := true

		for k, v := range cr.Spec.ForProvider.TargetLabels {
			if labels[k] != v {
				match = false
				break
			}
		}
		if match {
			fmt.Printf("\n\nMatching IoTDevice found: %s\n\n", device.GetName())
		}
	}

	cr.SetConditions(xpv1.Available())

	// ***********************************************************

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
	cr, ok := mg.(*v1alpha1.Experiment)
	if !ok {
		return managed.ExternalCreation{}, errors.New(errNotExperiment)
	}

	fmt.Printf("\nExperiment creation of: %s\n\n", cr.Name)

	// Namespace creation ***************************************


	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: cr.Spec.ForProvider.Namespace,
		},
	}

	err := c.kube.Create(ctx, ns)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, "failed to create namespace for experiment")
	} else {
		fmt.Printf("Namespace '%s' created for Experiment '%s'\n\n", cr.Spec.ForProvider.Namespace, cr.GetName())
	}

	return managed.ExternalCreation{
		// Optionally return any details that may be required to connect to the
		// external resource. These will be stored as the connection secret.
		ConnectionDetails: managed.ConnectionDetails{},
	}, nil
}

func (c *external) Update(ctx context.Context, mg resource.Managed) (managed.ExternalUpdate, error) {
	cr, ok := mg.(*v1alpha1.Experiment)
	if !ok {
		return managed.ExternalUpdate{}, errors.New(errNotExperiment)
	}

	fmt.Printf("Updating: %+v", cr)

	return managed.ExternalUpdate{
		// Optionally return any details that may be required to connect to the
		// external resource. These will be stored as the connection secret.
		ConnectionDetails: managed.ConnectionDetails{},
	}, nil
}

func (c *external) Delete(ctx context.Context, mg resource.Managed) (managed.ExternalDelete, error) {
	cr, ok := mg.(*v1alpha1.Experiment)
	if !ok {
		return managed.ExternalDelete{}, errors.New(errNotExperiment)
	}

	// Deleting associated namespace *************************************************

	fmt.Printf("\nDeleting Namespace for Experiment: %s\n\n", cr.Spec.ForProvider.Namespace)

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: cr.Spec.ForProvider.Namespace,
		},
	}

	if err := c.kube.Delete(ctx, ns); err != nil && !apierrors.IsNotFound(err) {
		return managed.ExternalDelete{}, errors.Wrap(err, "failed to delete namespace")
	}

	// Remove finalizer from the Experiment CRD **************************************
	// This is the only way I found to avoid the finalizer blocking the deletion

	cr.SetFinalizers(nil)
	if err := c.kube.Update(ctx, cr); err != nil {
		return managed.ExternalDelete{}, errors.Wrap(err, "failed to remove finalizer from experiment")
	}

	// ************************************************************

	return managed.ExternalDelete{}, nil
}

func (c *external) Disconnect(ctx context.Context) error {
	return nil
}
