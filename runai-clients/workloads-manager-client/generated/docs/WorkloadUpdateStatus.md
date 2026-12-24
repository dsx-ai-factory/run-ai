# WorkloadUpdateStatus

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**UpdateCount** | **int64** | the value of an update counter of a data in the system. |
**State** | [**WorkloadUpdateState**](WorkloadUpdateState.md) |  |
**Reason** | Pointer to **string** |  | [optional]
**Message** | Pointer to **string** |  | [optional]

## Methods

### NewWorkloadUpdateStatus

`func NewWorkloadUpdateStatus(updateCount int64, state WorkloadUpdateState, ) *WorkloadUpdateStatus`

NewWorkloadUpdateStatus instantiates a new WorkloadUpdateStatus object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadUpdateStatusWithDefaults

`func NewWorkloadUpdateStatusWithDefaults() *WorkloadUpdateStatus`

NewWorkloadUpdateStatusWithDefaults instantiates a new WorkloadUpdateStatus object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetUpdateCount

`func (o *WorkloadUpdateStatus) GetUpdateCount() int64`

GetUpdateCount returns the UpdateCount field if non-nil, zero value otherwise.

### GetUpdateCountOk

`func (o *WorkloadUpdateStatus) GetUpdateCountOk() (*int64, bool)`

GetUpdateCountOk returns a tuple with the UpdateCount field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdateCount

`func (o *WorkloadUpdateStatus) SetUpdateCount(v int64)`

SetUpdateCount sets UpdateCount field to given value.


### GetState

`func (o *WorkloadUpdateStatus) GetState() WorkloadUpdateState`

GetState returns the State field if non-nil, zero value otherwise.

### GetStateOk

`func (o *WorkloadUpdateStatus) GetStateOk() (*WorkloadUpdateState, bool)`

GetStateOk returns a tuple with the State field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetState

`func (o *WorkloadUpdateStatus) SetState(v WorkloadUpdateState)`

SetState sets State field to given value.


### GetReason

`func (o *WorkloadUpdateStatus) GetReason() string`

GetReason returns the Reason field if non-nil, zero value otherwise.

### GetReasonOk

`func (o *WorkloadUpdateStatus) GetReasonOk() (*string, bool)`

GetReasonOk returns a tuple with the Reason field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReason

`func (o *WorkloadUpdateStatus) SetReason(v string)`

SetReason sets Reason field to given value.

### HasReason

`func (o *WorkloadUpdateStatus) HasReason() bool`

HasReason returns a boolean if a field has been set.

### GetMessage

`func (o *WorkloadUpdateStatus) GetMessage() string`

GetMessage returns the Message field if non-nil, zero value otherwise.

### GetMessageOk

`func (o *WorkloadUpdateStatus) GetMessageOk() (*string, bool)`

GetMessageOk returns a tuple with the Message field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMessage

`func (o *WorkloadUpdateStatus) SetMessage(v string)`

SetMessage sets Message field to given value.

### HasMessage

`func (o *WorkloadUpdateStatus) HasMessage() bool`

HasMessage returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
