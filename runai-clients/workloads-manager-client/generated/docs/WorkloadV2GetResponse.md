# WorkloadV2GetResponse

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Workload** | [**WorkloadV2**](WorkloadV2.md) |  | 
**SyncInfo** | Pointer to [**WorkloadV2SyncInfo**](WorkloadV2SyncInfo.md) |  | [optional] 
**UpdateInfo** | Pointer to [**NullableWorkloadUpdateInfo**](WorkloadUpdateInfo.md) |  | [optional]

## Methods

### NewWorkloadV2GetResponse

`func NewWorkloadV2GetResponse(workload WorkloadV2, ) *WorkloadV2GetResponse`

NewWorkloadV2GetResponse instantiates a new WorkloadV2GetResponse object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadV2GetResponseWithDefaults

`func NewWorkloadV2GetResponseWithDefaults() *WorkloadV2GetResponse`

NewWorkloadV2GetResponseWithDefaults instantiates a new WorkloadV2GetResponse object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetWorkload

`func (o *WorkloadV2GetResponse) GetWorkload() WorkloadV2`

GetWorkload returns the Workload field if non-nil, zero value otherwise.

### GetWorkloadOk

`func (o *WorkloadV2GetResponse) GetWorkloadOk() (*WorkloadV2, bool)`

GetWorkloadOk returns a tuple with the Workload field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkload

`func (o *WorkloadV2GetResponse) SetWorkload(v WorkloadV2)`

SetWorkload sets Workload field to given value.


### GetSyncInfo

`func (o *WorkloadV2GetResponse) GetSyncInfo() WorkloadV2SyncInfo`

GetSyncInfo returns the SyncInfo field if non-nil, zero value otherwise.

### GetSyncInfoOk

`func (o *WorkloadV2GetResponse) GetSyncInfoOk() (*WorkloadV2SyncInfo, bool)`

GetSyncInfoOk returns a tuple with the SyncInfo field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSyncInfo

`func (o *WorkloadV2GetResponse) SetSyncInfo(v WorkloadV2SyncInfo)`

SetSyncInfo sets SyncInfo field to given value.

### HasSyncInfo

`func (o *WorkloadV2GetResponse) HasSyncInfo() bool`

HasSyncInfo returns a boolean if a field has been set.

### GetUpdateInfo

`func (o *WorkloadV2GetResponse) GetUpdateInfo() WorkloadUpdateInfo`

GetUpdateInfo returns the UpdateInfo field if non-nil, zero value otherwise.

### GetUpdateInfoOk

`func (o *WorkloadV2GetResponse) GetUpdateInfoOk() (*WorkloadUpdateInfo, bool)`

GetUpdateInfoOk returns a tuple with the UpdateInfo field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdateInfo

`func (o *WorkloadV2GetResponse) SetUpdateInfo(v WorkloadUpdateInfo)`

SetUpdateInfo sets UpdateInfo field to given value.

### HasUpdateInfo

`func (o *WorkloadV2GetResponse) HasUpdateInfo() bool`

HasUpdateInfo returns a boolean if a field has been set.

### SetUpdateInfoNil

`func (o *WorkloadV2GetResponse) SetUpdateInfoNil(b bool)`

 SetUpdateInfoNil sets the value for UpdateInfo to be an explicit nil

### UnsetUpdateInfo
`func (o *WorkloadV2GetResponse) UnsetUpdateInfo()`

UnsetUpdateInfo ensures that no value is present for UpdateInfo, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


