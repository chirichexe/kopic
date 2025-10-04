/*
Copyright 2025 The Crossplane Authors.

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

package v1alpha1

import (
	"reflect"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	xpv1 "github.com/crossplane/crossplane-runtime/apis/common/v1"
)

// IoTDeviceParameters are the configurable fields of a IoTDevice.
type IoTDeviceParameters struct {
	Name       string            `json:"name"`
	Labels     map[string]string `json:"labels,omitempty"`
	IP         string            `json:"ip"`
	DockerPort int               `json:"dockerPort,omitempty"`
	Status     string            `json:"status"`
}

// IoTDeviceObservation are the observable fields of a IoTDevice.
type IoTDeviceObservation struct {
	ContainerID string `json:"containerId,omitempty"`
	Status      string `json:"status,omitempty"`
	IPAddress   string `json:"ipAddress,omitempty"`
}

// A IoTDeviceSpec defines the desired state of a IoTDevice.
type IoTDeviceSpec struct {
	xpv1.ResourceSpec `json:",inline"`
	ForProvider       IoTDeviceParameters `json:"forProvider"`
}

// IoTDeviceAtProvider contiene i campi osservabili del device.
// +kubebuilder:object:generate=true
type IoTDeviceAtProvider struct {
	// ContainerIDs è la lista di tutti i containerID associati agli Experiment.
	// +optional
	ContainerIDs []string `json:"containerIDs,omitempty"`
}

// A IoTDeviceStatus represents the observed state of a IoTDevice.
// +kubebuilder:subresource:status
type IoTDeviceStatus struct {
	xpv1.ResourceStatus `json:",inline"`
	// AtProvider riporta i campi popolati dal provider.
	// +optional
	AtProvider IoTDeviceAtProvider `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// A IoTDevice is an example API type.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="IP",type="string",JSONPath=".status.atProvider.ipAddress"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,iotprovider}
type IoTDevice struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   IoTDeviceSpec   `json:"spec"`
	Status IoTDeviceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// IoTDeviceList contains a list of IoTDevice
type IoTDeviceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []IoTDevice `json:"items"`
}

// IoTDevice type metadata.
var (
	IoTDeviceKind             = reflect.TypeOf(IoTDevice{}).Name()
	IoTDeviceGroupKind        = schema.GroupKind{Group: Group, Kind: IoTDeviceKind}.String()
	IoTDeviceKindAPIVersion   = IoTDeviceKind + "." + SchemeGroupVersion.String()
	IoTDeviceGroupVersionKind = SchemeGroupVersion.WithKind(IoTDeviceKind)
)

func init() {
	SchemeBuilder.Register(&IoTDevice{}, &IoTDeviceList{})
}

