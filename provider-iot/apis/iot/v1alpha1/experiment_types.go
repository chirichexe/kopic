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

// ExperimentParameters are the configurable fields of a Experiment.
type ExperimentParameters struct {
	Name         string            `json:"name"`
	Namespace    string            `json:"namespace"`
	TargetLabels map[string]string `json:"targetLabels,omitempty"`

	// Container informations
	Image   string            `json:"image,omitempty"`
	Command []string          `json:"command,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Ports   []PortMapping     `json:"ports,omitempty"`
	Volumes []VolumeMount     `json:"volumes,omitempty"`
	Restart string            `json:"restartPolicy,omitempty"`
	
	// Network informations
	NetworkMode string `json:"networkMode,omitempty"`
}

// new fields
type PortMapping struct {
	ContainerPort int `json:"containerPort"`
	HostPort      int `json:"hostPort,omitempty"`
}

type VolumeMount struct {
	HostPath      string `json:"hostPath"`
	ContainerPath string `json:"containerPath"`
}

// ExperimentObservation are the observable fields of a Experiment.
type ExperimentObservation struct {
	ObservableField string `json:"observableField,omitempty"`
}

// A ExperimentSpec defines the desired state of a Experiment.
type ExperimentSpec struct {
	xpv1.ResourceSpec `json:",inline"`
	ForProvider       ExperimentParameters `json:"forProvider"`
}

// A ExperimentStatus represents the observed state of a Experiment.
// +kubebuilder:object:generate=true
type ExperimentAtProvider struct {
	// ContainerID è l'ID del container Docker associato all'esperimento.
	// +optional
	ContainerID string `json:"containerID,omitempty"`

	// ContainerState è lo stato corrente ("running", "exited", etc.).
	// +optional
	ContainerState string `json:"containerState,omitempty"`
}

type ExperimentStatus struct {
	xpv1.ResourceStatus `json:",inline"`
	// +optional
	ContainerID string `json:"containerID,omitempty"`
	// +optional
	ContainerState string `json:"containerState,omitempty"`
}

// +kubebuilder:object:root=true

// A Experiment is an example API type.
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane\\.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,categories={crossplane,managed,iotprovider}
type Experiment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ExperimentSpec   `json:"spec"`
	Status ExperimentStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ExperimentList contains a list of Experiment
type ExperimentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Experiment `json:"items"`
}

// Experiment type metadata.
var (
	ExperimentKind             = reflect.TypeOf(Experiment{}).Name()
	ExperimentGroupKind        = schema.GroupKind{Group: Group, Kind: ExperimentKind}.String()
	ExperimentKindAPIVersion   = ExperimentKind + "." + SchemeGroupVersion.String()
	ExperimentGroupVersionKind = SchemeGroupVersion.WithKind(ExperimentKind)
)

func init() {
	SchemeBuilder.Register(&Experiment{}, &ExperimentList{})
}
