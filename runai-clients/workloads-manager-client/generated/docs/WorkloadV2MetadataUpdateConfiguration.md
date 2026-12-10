# WorkloadV2MetadataUpdateConfiguration

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Mnnvl** | Pointer to [**NullableMnnvlMode**](MnnvlMode.md) |  | [optional]
**Networking** | Pointer to [**[]NetworkingEndpoint**](NetworkingEndpoint.md) | Networking endpoint configurations for the workload (external access, services with auth). Requires cluster version 3.0.0 or later.  | [optional]
**UserCredentials** | Pointer to [**NullableWorkloadV2UpdateConfigurationUserCredentials**](WorkloadV2UpdateConfigurationUserCredentials.md) |  | [optional]
**Pvcs** | Pointer to [**[]WorkloadV2UpdateConfigurationPvc**](WorkloadV2UpdateConfigurationPvc.md) | PVCs to create and reconcile alongside the workload. | [optional]
**PvcsConfig** | Pointer to [**NullableWorkloadV2UpdateConfigurationPvcsConfig**](WorkloadV2UpdateConfigurationPvcsConfig.md) |  | [optional]
**InferenceRouting** | Pointer to [**NullableWorkloadV2ConfigurationInferenceRouting**](WorkloadV2ConfigurationInferenceRouting.md) |  | [optional]

## Methods

### NewWorkloadV2MetadataUpdateConfiguration

`func NewWorkloadV2MetadataUpdateConfiguration() *WorkloadV2MetadataUpdateConfiguration`

NewWorkloadV2MetadataUpdateConfiguration instantiates a new WorkloadV2MetadataUpdateConfiguration object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadV2MetadataUpdateConfigurationWithDefaults

`func NewWorkloadV2MetadataUpdateConfigurationWithDefaults() *WorkloadV2MetadataUpdateConfiguration`

NewWorkloadV2MetadataUpdateConfigurationWithDefaults instantiates a new WorkloadV2MetadataUpdateConfiguration object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetMnnvl

`func (o *WorkloadV2MetadataUpdateConfiguration) GetMnnvl() MnnvlMode`

GetMnnvl returns the Mnnvl field if non-nil, zero value otherwise.

### GetMnnvlOk

`func (o *WorkloadV2MetadataUpdateConfiguration) GetMnnvlOk() (*MnnvlMode, bool)`

GetMnnvlOk returns a tuple with the Mnnvl field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMnnvl

`func (o *WorkloadV2MetadataUpdateConfiguration) SetMnnvl(v MnnvlMode)`

SetMnnvl sets Mnnvl field to given value.

### HasMnnvl

`func (o *WorkloadV2MetadataUpdateConfiguration) HasMnnvl() bool`

HasMnnvl returns a boolean if a field has been set.

### SetMnnvlNil

`func (o *WorkloadV2MetadataUpdateConfiguration) SetMnnvlNil(b bool)`

 SetMnnvlNil sets the value for Mnnvl to be an explicit nil

### UnsetMnnvl
`func (o *WorkloadV2MetadataUpdateConfiguration) UnsetMnnvl()`

UnsetMnnvl ensures that no value is present for Mnnvl, not even an explicit nil
### GetNetworking

`func (o *WorkloadV2MetadataUpdateConfiguration) GetNetworking() []NetworkingEndpoint`

GetNetworking returns the Networking field if non-nil, zero value otherwise.

### GetNetworkingOk

`func (o *WorkloadV2MetadataUpdateConfiguration) GetNetworkingOk() (*[]NetworkingEndpoint, bool)`

GetNetworkingOk returns a tuple with the Networking field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNetworking

`func (o *WorkloadV2MetadataUpdateConfiguration) SetNetworking(v []NetworkingEndpoint)`

SetNetworking sets Networking field to given value.

### HasNetworking

`func (o *WorkloadV2MetadataUpdateConfiguration) HasNetworking() bool`

HasNetworking returns a boolean if a field has been set.

### SetNetworkingNil

`func (o *WorkloadV2MetadataUpdateConfiguration) SetNetworkingNil(b bool)`

 SetNetworkingNil sets the value for Networking to be an explicit nil

### UnsetNetworking
`func (o *WorkloadV2MetadataUpdateConfiguration) UnsetNetworking()`

UnsetNetworking ensures that no value is present for Networking, not even an explicit nil
### GetUserCredentials

`func (o *WorkloadV2MetadataUpdateConfiguration) GetUserCredentials() WorkloadV2UpdateConfigurationUserCredentials`

GetUserCredentials returns the UserCredentials field if non-nil, zero value otherwise.

### GetUserCredentialsOk

`func (o *WorkloadV2MetadataUpdateConfiguration) GetUserCredentialsOk() (*WorkloadV2UpdateConfigurationUserCredentials, bool)`

GetUserCredentialsOk returns a tuple with the UserCredentials field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUserCredentials

`func (o *WorkloadV2MetadataUpdateConfiguration) SetUserCredentials(v WorkloadV2UpdateConfigurationUserCredentials)`

SetUserCredentials sets UserCredentials field to given value.

### HasUserCredentials

`func (o *WorkloadV2MetadataUpdateConfiguration) HasUserCredentials() bool`

HasUserCredentials returns a boolean if a field has been set.

### SetUserCredentialsNil

`func (o *WorkloadV2MetadataUpdateConfiguration) SetUserCredentialsNil(b bool)`

 SetUserCredentialsNil sets the value for UserCredentials to be an explicit nil

### UnsetUserCredentials
`func (o *WorkloadV2MetadataUpdateConfiguration) UnsetUserCredentials()`

UnsetUserCredentials ensures that no value is present for UserCredentials, not even an explicit nil
### GetPvcs

`func (o *WorkloadV2MetadataUpdateConfiguration) GetPvcs() []WorkloadV2UpdateConfigurationPvc`

GetPvcs returns the Pvcs field if non-nil, zero value otherwise.

### GetPvcsOk

`func (o *WorkloadV2MetadataUpdateConfiguration) GetPvcsOk() (*[]WorkloadV2UpdateConfigurationPvc, bool)`

GetPvcsOk returns a tuple with the Pvcs field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPvcs

`func (o *WorkloadV2MetadataUpdateConfiguration) SetPvcs(v []WorkloadV2UpdateConfigurationPvc)`

SetPvcs sets Pvcs field to given value.

### HasPvcs

`func (o *WorkloadV2MetadataUpdateConfiguration) HasPvcs() bool`

HasPvcs returns a boolean if a field has been set.

### SetPvcsNil

`func (o *WorkloadV2MetadataUpdateConfiguration) SetPvcsNil(b bool)`

 SetPvcsNil sets the value for Pvcs to be an explicit nil

### UnsetPvcs
`func (o *WorkloadV2MetadataUpdateConfiguration) UnsetPvcs()`

UnsetPvcs ensures that no value is present for Pvcs, not even an explicit nil
### GetPvcsConfig

`func (o *WorkloadV2MetadataUpdateConfiguration) GetPvcsConfig() WorkloadV2UpdateConfigurationPvcsConfig`

GetPvcsConfig returns the PvcsConfig field if non-nil, zero value otherwise.

### GetPvcsConfigOk

`func (o *WorkloadV2MetadataUpdateConfiguration) GetPvcsConfigOk() (*WorkloadV2UpdateConfigurationPvcsConfig, bool)`

GetPvcsConfigOk returns a tuple with the PvcsConfig field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPvcsConfig

`func (o *WorkloadV2MetadataUpdateConfiguration) SetPvcsConfig(v WorkloadV2UpdateConfigurationPvcsConfig)`

SetPvcsConfig sets PvcsConfig field to given value.

### HasPvcsConfig

`func (o *WorkloadV2MetadataUpdateConfiguration) HasPvcsConfig() bool`

HasPvcsConfig returns a boolean if a field has been set.

### SetPvcsConfigNil

`func (o *WorkloadV2MetadataUpdateConfiguration) SetPvcsConfigNil(b bool)`

 SetPvcsConfigNil sets the value for PvcsConfig to be an explicit nil

### UnsetPvcsConfig
`func (o *WorkloadV2MetadataUpdateConfiguration) UnsetPvcsConfig()`

UnsetPvcsConfig ensures that no value is present for PvcsConfig, not even an explicit nil
### GetInferenceRouting

`func (o *WorkloadV2MetadataUpdateConfiguration) GetInferenceRouting() WorkloadV2ConfigurationInferenceRouting`

GetInferenceRouting returns the InferenceRouting field if non-nil, zero value otherwise.

### GetInferenceRoutingOk

`func (o *WorkloadV2MetadataUpdateConfiguration) GetInferenceRoutingOk() (*WorkloadV2ConfigurationInferenceRouting, bool)`

GetInferenceRoutingOk returns a tuple with the InferenceRouting field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetInferenceRouting

`func (o *WorkloadV2MetadataUpdateConfiguration) SetInferenceRouting(v WorkloadV2ConfigurationInferenceRouting)`

SetInferenceRouting sets InferenceRouting field to given value.

### HasInferenceRouting

`func (o *WorkloadV2MetadataUpdateConfiguration) HasInferenceRouting() bool`

HasInferenceRouting returns a boolean if a field has been set.

### SetInferenceRoutingNil

`func (o *WorkloadV2MetadataUpdateConfiguration) SetInferenceRoutingNil(b bool)`

 SetInferenceRoutingNil sets the value for InferenceRouting to be an explicit nil

### UnsetInferenceRouting
`func (o *WorkloadV2MetadataUpdateConfiguration) UnsetInferenceRouting()`

UnsetInferenceRouting ensures that no value is present for InferenceRouting, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


