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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// SourceRef points to an optional LLMInferenceService.
type SourceRef struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Namespace  string `json:"namespace,omitempty"`
}

// LLMModelSpec defines model metadata for inference.
type LLMModelSpec struct {
	URI  string `json:"uri"`
	Name string `json:"name,omitempty"`
}

// ParallelismSpec defines parallel dimensions used by backend workers.
type ParallelismSpec struct {
	Tensor   int32 `json:"tensor,omitempty"`
	Pipeline int32 `json:"pipeline,omitempty"`
	Data     int32 `json:"data,omitempty"`
	Expert   int32 `json:"expert,omitempty"`
}

// InferenceEngineWorkloadSpec describes a single backend workload template.
type InferenceEngineWorkloadSpec struct {
	Replicas    int32            `json:"replicas,omitempty"`
	Parallelism *ParallelismSpec `json:"parallelism,omitempty"`
	// Template is the Pod template for this inference workload (aggregate decode, or PD prefill/decode).
	// +optional
	Template *corev1.PodTemplateSpec `json:"template,omitempty"`
	// Worker is the worker Pod template for multi-node / distributed setups when parallelism requires it.
	// +optional
	Worker *corev1.PodTemplateSpec `json:"worker,omitempty"`
}

// ComponentSpec describes a generic optional component.
type ComponentSpec struct {
	Enabled     *bool `json:"enabled,omitempty"`
	Replicas    int32 `json:"replicas,omitempty"`
	ServicePort int32 `json:"servicePort,omitempty"`
	// Template is the Pod template for the component Deployment (metadata + spec).
	// Container images and imagePullPolicy are set on spec.containers (same as a Deployment pod template).
	// +optional
	Template *corev1.PodTemplateSpec `json:"template,omitempty"`
}

// PDModeServingSpec defines prefill/decode split serving mode.
type PDModeServingSpec struct {
	Prefill     *InferenceEngineWorkloadSpec `json:"prefill,omitempty"`
	Decode      *InferenceEngineWorkloadSpec `json:"decode,omitempty"`
	ProxyServer *ComponentSpec               `json:"proxyServer,omitempty"`
}

// InferenceEngineSpec supports either aggregate or pd mode.
type InferenceEngineSpec struct {
	Aggregate *InferenceEngineWorkloadSpec `json:"aggregate,omitempty"`
	PD        *PDModeServingSpec           `json:"pd,omitempty"`
}

// NamedRef points to external route/gateway resources by name.
type NamedRef struct {
	Name string `json:"name"`
}

// GatewayAPIRefSpec defines refs plus optional embedded spec overlays.
type GatewayAPIRefSpec struct {
	Refs []NamedRef `json:"refs,omitempty"`
	// +optional
	Spec runtime.RawExtension `json:"spec,omitempty"`
}

// IntelligentGatewayRoutingSpec defines router and gateway-api relation.
type IntelligentGatewayRoutingSpec struct {
	Router        *ComponentSpec     `json:"router,omitempty"`
	HTTPRoute     *GatewayAPIRefSpec `json:"httpRoute,omitempty"`
	Gateway       *GatewayAPIRefSpec `json:"gateway,omitempty"`
	InferencePool *GatewayAPIRefSpec `json:"inferencePool,omitempty"`
}

// CacheIndexerServiceDiscovery defines cache-indexer discovery behavior.
type CacheIndexerServiceDiscovery struct {
	LabelSelector   string `json:"labelSelector,omitempty"`
	RefreshInterval int32  `json:"refreshInterval,omitempty"`
}

// CacheIndexerComponentSpec extends ComponentSpec with service discovery.
type CacheIndexerComponentSpec struct {
	ComponentSpec    `json:",inline"`
	ServiceDiscovery *CacheIndexerServiceDiscovery `json:"serviceDiscovery,omitempty"`
}

// MooncakeComponentSpec groups mooncake sub-components.
type MooncakeComponentSpec struct {
	Enabled        *bool          `json:"enabled,omitempty"`
	Master         *ComponentSpec `json:"master,omitempty"`
	MetadataServer *ComponentSpec `json:"metadataServer,omitempty"`
}

// PDOrchestratorComponentSpec groups pd-orchestrator sub-components.
type PDOrchestratorComponentSpec struct {
	ElasticScaler        *ComponentSpec `json:"elasticScaler,omitempty"`
	Tidal                *ComponentSpec `json:"tidal,omitempty"`
	ResourceScalingGroup *ComponentSpec `json:"resourceScalingGroup,omitempty"`
}

// EagleEyeComponentSpec groups eagle-eye sub-components.
type EagleEyeComponentSpec struct {
	HardwareMonitor   *ComponentSpec `json:"hardwareMonitor,omitempty"`
	HardwareDiagnosis *ComponentSpec `json:"hardwareDiagnosis,omitempty"`
}

// InfernexComponentsSpec defines optional InferNex side components.
type InfernexComponentsSpec struct {
	CacheIndexer   *CacheIndexerComponentSpec   `json:"cacheIndexer,omitempty"`
	Mooncake       *MooncakeComponentSpec       `json:"mooncake,omitempty"`
	PDOrchestrator *PDOrchestratorComponentSpec `json:"pdOrchestrator,omitempty"`
	EagleEye       *EagleEyeComponentSpec       `json:"eagleEye,omitempty"`
}

// InferNexServiceSpec defines the desired state of InferNexService.
type InferNexServiceSpec struct {
	SourceRef                 *SourceRef                     `json:"sourceRef,omitempty"`
	// BaseRefs lists InferNexServiceConfig templates to merge in order.
	// Later refs override earlier refs when they set the same field.
	// If empty, controller falls back to mode-based defaults (aggregate/pd).
	BaseRefs                  []NamedRef                     `json:"baseRefs,omitempty"`
	Model                     *LLMModelSpec                  `json:"model,omitempty"`
	Engine                    *InferenceEngineSpec           `json:"engine,omitempty"`
	IntelligentGatewayRouting *IntelligentGatewayRoutingSpec `json:"intelligentGatewayRouting,omitempty"`
	Components                *InfernexComponentsSpec        `json:"components,omitempty"`
}

// ComponentStatus describes one component runtime status.
type ComponentStatus struct {
	Ready   bool   `json:"ready"`
	Message string `json:"message,omitempty"`
}

// InferNexComponentStatuses groups status of managed InferNex components.
type InferNexComponentStatuses struct {
	ProxyServer    *ComponentStatus `json:"proxyServer,omitempty"`
	CacheIndexer   *ComponentStatus `json:"cacheIndexer,omitempty"`
	Mooncake       *ComponentStatus `json:"mooncake,omitempty"`
	PDOrchestrator *ComponentStatus `json:"pdOrchestrator,omitempty"`
	EagleEye       *ComponentStatus `json:"eagleEye,omitempty"`
}

// InferNexServiceStatus defines the observed state of InferNexService.
type InferNexServiceStatus struct {
	// Mode is the effective serving mode: aggregate or pd.
	Mode string `json:"mode,omitempty"`

	// Ready indicates whether InferNex managed components are overall ready.
	Ready bool `json:"ready,omitempty"`

	// ObservedGeneration is the latest generation acted on by controller.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Components summarizes per-component readiness.
	// +optional
	Components *InferNexComponentStatuses `json:"components,omitempty"`

	// conditions represent the current state of the InferNexService resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=insvc
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type=boolean,JSONPath=".status.ready"
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Mode",type=string,JSONPath=".status.mode"

// InferNexService is the Schema for the infernexservices API
type InferNexService struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// spec defines the desired state of InferNexService
	// +required
	Spec InferNexServiceSpec `json:"spec"`

	// status defines the observed state of InferNexService
	// +optional
	Status InferNexServiceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// InferNexServiceList contains a list of InferNexService
type InferNexServiceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []InferNexService `json:"items"`
}

func init() {
	SchemeBuilder.Register(&InferNexService{}, &InferNexServiceList{})
}
