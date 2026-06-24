/*
Copyright 2026.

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
	corev1 "k8s.io/api/core/v1"
	resource "k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// VexInstancePhase describes the high-level lifecycle state of a VexInstance.
type VexInstancePhase string

const (
	VexInstancePhasePending VexInstancePhase = "Pending"
	VexInstancePhaseReady   VexInstancePhase = "Ready"
	VexInstancePhaseError   VexInstancePhase = "Error"
)

// VexConfig contains the Vex runtime settings that are rendered into vex.conf.
type VexConfig struct {
	// MaxMemory maps to Vex maxmemory, for example "512mb" or "1gb".
	// +optional
	MaxMemory string `json:"maxMemory,omitempty"`

	// EvictionPolicy maps to Vex maxmemory-policy.
	// +kubebuilder:validation:Enum=noeviction;allkeys-lru
	// +kubebuilder:default:=noeviction
	// +optional
	EvictionPolicy string `json:"evictionPolicy,omitempty"`

	// Workers enables Vex reactor worker count. When omitted, Vex auto-detects.
	// +kubebuilder:validation:Minimum=1
	// +optional
	Workers *int32 `json:"workers,omitempty"`

	// MaxClients maps to Vex maxclients.
	// +kubebuilder:validation:Minimum=1
	// +optional
	MaxClients *int32 `json:"maxClients,omitempty"`

	// LogLevel maps to Vex loglevel.
	// +kubebuilder:validation:Enum=debug;info;warn;error
	// +kubebuilder:default:=info
	// +optional
	LogLevel string `json:"logLevel,omitempty"`

	// NoPersistence disables Vex persistence.
	// +optional
	NoPersistence bool `json:"noPersistence,omitempty"`
}

// VexStorage configures the persistent data volume used by Vex.
type VexStorage struct {
	// Size is the requested persistent volume size.
	// +kubebuilder:default:="10Gi"
	// +optional
	Size resource.Quantity `json:"size,omitempty"`

	// StorageClassName selects the StorageClass used for Vex data.
	// +optional
	StorageClassName *string `json:"storageClassName,omitempty"`
}

// VexInstanceSpec defines the desired state of VexInstance.
type VexInstanceSpec struct {
	// Image is the Vex container image to run.
	// +kubebuilder:default:="ghcr.io/pratyush-sngh/vex:latest"
	// +optional
	Image string `json:"image,omitempty"`

	// Replicas is the number of Vex pods to run. v0.1 is intended for one replica.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default:=1
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`

	// Port is the RESP port exposed by Vex.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +kubebuilder:default:=6380
	// +optional
	Port *int32 `json:"port,omitempty"`

	// MetricsPort is reserved for a future Vex metrics endpoint.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	// +optional
	MetricsPort *int32 `json:"metricsPort,omitempty"`

	// Resources configures CPU and memory requests and limits for Vex pods.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// Config is rendered into /etc/vex/vex.conf.
	// +optional
	Config VexConfig `json:"config,omitempty"`

	// Storage configures the persistent data volume used by Vex.
	// +optional
	Storage VexStorage `json:"storage,omitempty"`
}

// VexInstanceStatus defines the observed state of VexInstance.
type VexInstanceStatus struct {
	// ReadyReplicas is the number of ready Vex pods.
	// +optional
	ReadyReplicas int32 `json:"readyReplicas,omitempty"`

	// Phase is a summary of the current lifecycle state.
	// +optional
	Phase VexInstancePhase `json:"phase,omitempty"`

	// ServiceName is the Kubernetes Service created for clients.
	// +optional
	ServiceName string `json:"serviceName,omitempty"`

	// Conditions describe the detailed state of the VexInstance.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=`.status.readyReplicas`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Service",type=string,JSONPath=`.status.serviceName`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// VexInstance is the Schema for the vexinstances API.
type VexInstance struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   VexInstanceSpec   `json:"spec,omitempty"`
	Status VexInstanceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// VexInstanceList contains a list of VexInstance.
type VexInstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VexInstance `json:"items"`
}

func init() {
	SchemeBuilder.Register(&VexInstance{}, &VexInstanceList{})
}
