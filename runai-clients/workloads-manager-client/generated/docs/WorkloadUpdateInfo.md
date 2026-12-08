# WorkloadUpdateInfo

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**UpdateStatus** | [**WorkloadUpdateStatus**](WorkloadUpdateStatus.md) |  |
**LastAccepted** | [**NullableWorkloadConfigurationSnapshot**](WorkloadConfigurationSnapshot.md) |  |

## Methods

### NewWorkloadUpdateInfo

`func NewWorkloadUpdateInfo(updateStatus WorkloadUpdateStatus, lastAccepted NullableWorkloadConfigurationSnapshot, ) *WorkloadUpdateInfo`

NewWorkloadUpdateInfo instantiates a new WorkloadUpdateInfo object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadUpdateInfoWithDefaults

`func NewWorkloadUpdateInfoWithDefaults() *WorkloadUpdateInfo`

NewWorkloadUpdateInfoWithDefaults instantiates a new WorkloadUpdateInfo object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetUpdateStatus

`func (o *WorkloadUpdateInfo) GetUpdateStatus() WorkloadUpdateStatus`

GetUpdateStatus returns the UpdateStatus field if non-nil, zero value otherwise.

### GetUpdateStatusOk

`func (o *WorkloadUpdateInfo) GetUpdateStatusOk() (*WorkloadUpdateStatus, bool)`

GetUpdateStatusOk returns a tuple with the UpdateStatus field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdateStatus

`func (o *WorkloadUpdateInfo) SetUpdateStatus(v WorkloadUpdateStatus)`

SetUpdateStatus sets UpdateStatus field to given value.


### GetLastAccepted

`func (o *WorkloadUpdateInfo) GetLastAccepted() WorkloadConfigurationSnapshot`

GetLastAccepted returns the LastAccepted field if non-nil, zero value otherwise.

### GetLastAcceptedOk

`func (o *WorkloadUpdateInfo) GetLastAcceptedOk() (*WorkloadConfigurationSnapshot, bool)`

GetLastAcceptedOk returns a tuple with the LastAccepted field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastAccepted

`func (o *WorkloadUpdateInfo) SetLastAccepted(v WorkloadConfigurationSnapshot)`

SetLastAccepted sets LastAccepted field to given value.


### SetLastAcceptedNil

`func (o *WorkloadUpdateInfo) SetLastAcceptedNil(b bool)`

 SetLastAcceptedNil sets the value for LastAccepted to be an explicit nil

### UnsetLastAccepted
`func (o *WorkloadUpdateInfo) UnsetLastAccepted()`

UnsetLastAccepted ensures that no value is present for LastAccepted, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
