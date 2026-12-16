# WorkloadConfigurationSnapshot

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**UpdateCount** | **int64** | the value of an update counter of a data in the system. |
**RawManifest** | **map[string]interface{}** | The full Kubernetes manifest for the workload in JSON form. Mutually exclusive with manifestEncodedBase64. |
**WorkloadManifest** | **map[string]interface{}** | The full Kubernetes manifest for the workload in JSON form. Mutually exclusive with manifestEncodedBase64. |
**Configuration** | Pointer to [**WorkloadV2Configuration**](WorkloadV2Configuration.md) |  | [optional]

## Methods

### NewWorkloadConfigurationSnapshot

`func NewWorkloadConfigurationSnapshot(updateCount int64, rawManifest map[string]interface{}, workloadManifest map[string]interface{}, ) *WorkloadConfigurationSnapshot`

NewWorkloadConfigurationSnapshot instantiates a new WorkloadConfigurationSnapshot object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadConfigurationSnapshotWithDefaults

`func NewWorkloadConfigurationSnapshotWithDefaults() *WorkloadConfigurationSnapshot`

NewWorkloadConfigurationSnapshotWithDefaults instantiates a new WorkloadConfigurationSnapshot object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetUpdateCount

`func (o *WorkloadConfigurationSnapshot) GetUpdateCount() int64`

GetUpdateCount returns the UpdateCount field if non-nil, zero value otherwise.

### GetUpdateCountOk

`func (o *WorkloadConfigurationSnapshot) GetUpdateCountOk() (*int64, bool)`

GetUpdateCountOk returns a tuple with the UpdateCount field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdateCount

`func (o *WorkloadConfigurationSnapshot) SetUpdateCount(v int64)`

SetUpdateCount sets UpdateCount field to given value.


### GetRawManifest

`func (o *WorkloadConfigurationSnapshot) GetRawManifest() map[string]interface{}`

GetRawManifest returns the RawManifest field if non-nil, zero value otherwise.

### GetRawManifestOk

`func (o *WorkloadConfigurationSnapshot) GetRawManifestOk() (*map[string]interface{}, bool)`

GetRawManifestOk returns a tuple with the RawManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRawManifest

`func (o *WorkloadConfigurationSnapshot) SetRawManifest(v map[string]interface{})`

SetRawManifest sets RawManifest field to given value.


### GetWorkloadManifest

`func (o *WorkloadConfigurationSnapshot) GetWorkloadManifest() map[string]interface{}`

GetWorkloadManifest returns the WorkloadManifest field if non-nil, zero value otherwise.

### GetWorkloadManifestOk

`func (o *WorkloadConfigurationSnapshot) GetWorkloadManifestOk() (*map[string]interface{}, bool)`

GetWorkloadManifestOk returns a tuple with the WorkloadManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkloadManifest

`func (o *WorkloadConfigurationSnapshot) SetWorkloadManifest(v map[string]interface{})`

SetWorkloadManifest sets WorkloadManifest field to given value.


### GetConfiguration

`func (o *WorkloadConfigurationSnapshot) GetConfiguration() WorkloadV2Configuration`

GetConfiguration returns the Configuration field if non-nil, zero value otherwise.

### GetConfigurationOk

`func (o *WorkloadConfigurationSnapshot) GetConfigurationOk() (*WorkloadV2Configuration, bool)`

GetConfigurationOk returns a tuple with the Configuration field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetConfiguration

`func (o *WorkloadConfigurationSnapshot) SetConfiguration(v WorkloadV2Configuration)`

SetConfiguration sets Configuration field to given value.

### HasConfiguration

`func (o *WorkloadConfigurationSnapshot) HasConfiguration() bool`

HasConfiguration returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
