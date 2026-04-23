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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// InferNexServiceConfigSpec defines a reusable template spec for InferNexService.
type InferNexServiceConfigSpec struct {
	// Keep Config and Service in the same schema model for merge compatibility.
	InferNexServiceSpec `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:shortName=insvccfg

// InferNexServiceConfig is the Schema for the infernexserviceconfigs API
type InferNexServiceConfig struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// spec defines the desired state of InferNexServiceConfig
	// +required
	Spec InferNexServiceConfigSpec `json:"spec"`
}

// +kubebuilder:object:root=true

// InferNexServiceConfigList contains a list of InferNexServiceConfig
type InferNexServiceConfigList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []InferNexServiceConfig `json:"items"`
}

func init() {
	SchemeBuilder.Register(&InferNexServiceConfig{}, &InferNexServiceConfigList{})
}
