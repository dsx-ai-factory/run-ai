# WorkloadUpdateReport

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**RunnerUid** | **string** |  | 
**UpdateCount** | **int64** |  | 
**LastAcceptedUpdateCount** | Pointer to **NullableInt64** | Highest update count cluster-sync observed as accepted for this runner. | [optional]
**ObservedGeneration** | Pointer to **NullableInt64** | Generation observed by the condition that established Accepted or AttemptFailed. Omitted for Pending and Delivered. | [optional] 
**State** | [**WorkloadUpdateReportState**](WorkloadUpdateReportState.md) |  | 
**Reason** | Pointer to **string** |  | [optional] 
**Message** | Pointer to **string** |  | [optional] 

## Methods

### NewWorkloadUpdateReport

`func NewWorkloadUpdateReport(runnerUid string, updateCount int64, state WorkloadUpdateReportState, ) *WorkloadUpdateReport`

NewWorkloadUpdateReport instantiates a new WorkloadUpdateReport object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadUpdateReportWithDefaults

`func NewWorkloadUpdateReportWithDefaults() *WorkloadUpdateReport`

NewWorkloadUpdateReportWithDefaults instantiates a new WorkloadUpdateReport object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetRunnerUid

`func (o *WorkloadUpdateReport) GetRunnerUid() string`

GetRunnerUid returns the RunnerUid field if non-nil, zero value otherwise.

### GetRunnerUidOk

`func (o *WorkloadUpdateReport) GetRunnerUidOk() (*string, bool)`

GetRunnerUidOk returns a tuple with the RunnerUid field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRunnerUid

`func (o *WorkloadUpdateReport) SetRunnerUid(v string)`

SetRunnerUid sets RunnerUid field to given value.


### GetUpdateCount

`func (o *WorkloadUpdateReport) GetUpdateCount() int64`

GetUpdateCount returns the UpdateCount field if non-nil, zero value otherwise.

### GetUpdateCountOk

`func (o *WorkloadUpdateReport) GetUpdateCountOk() (*int64, bool)`

GetUpdateCountOk returns a tuple with the UpdateCount field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdateCount

`func (o *WorkloadUpdateReport) SetUpdateCount(v int64)`

SetUpdateCount sets UpdateCount field to given value.


### GetLastAcceptedUpdateCount

`func (o *WorkloadUpdateReport) GetLastAcceptedUpdateCount() int64`

GetLastAcceptedUpdateCount returns the LastAcceptedUpdateCount field if non-nil, zero value otherwise.

### GetLastAcceptedUpdateCountOk

`func (o *WorkloadUpdateReport) GetLastAcceptedUpdateCountOk() (*int64, bool)`

GetLastAcceptedUpdateCountOk returns a tuple with the LastAcceptedUpdateCount field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastAcceptedUpdateCount

`func (o *WorkloadUpdateReport) SetLastAcceptedUpdateCount(v int64)`

SetLastAcceptedUpdateCount sets LastAcceptedUpdateCount field to given value.

### HasLastAcceptedUpdateCount

`func (o *WorkloadUpdateReport) HasLastAcceptedUpdateCount() bool`

HasLastAcceptedUpdateCount returns a boolean if a field has been set.

### SetLastAcceptedUpdateCountNil

`func (o *WorkloadUpdateReport) SetLastAcceptedUpdateCountNil(b bool)`

 SetLastAcceptedUpdateCountNil sets the value for LastAcceptedUpdateCount to be an explicit nil

### UnsetLastAcceptedUpdateCount
`func (o *WorkloadUpdateReport) UnsetLastAcceptedUpdateCount()`

UnsetLastAcceptedUpdateCount ensures that no value is present for LastAcceptedUpdateCount, not even an explicit nil
### GetObservedGeneration

`func (o *WorkloadUpdateReport) GetObservedGeneration() int64`

GetObservedGeneration returns the ObservedGeneration field if non-nil, zero value otherwise.

### GetObservedGenerationOk

`func (o *WorkloadUpdateReport) GetObservedGenerationOk() (*int64, bool)`

GetObservedGenerationOk returns a tuple with the ObservedGeneration field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetObservedGeneration

`func (o *WorkloadUpdateReport) SetObservedGeneration(v int64)`

SetObservedGeneration sets ObservedGeneration field to given value.

### HasObservedGeneration

`func (o *WorkloadUpdateReport) HasObservedGeneration() bool`

HasObservedGeneration returns a boolean if a field has been set.

### SetObservedGenerationNil

`func (o *WorkloadUpdateReport) SetObservedGenerationNil(b bool)`

 SetObservedGenerationNil sets the value for ObservedGeneration to be an explicit nil

### UnsetObservedGeneration
`func (o *WorkloadUpdateReport) UnsetObservedGeneration()`

UnsetObservedGeneration ensures that no value is present for ObservedGeneration, not even an explicit nil
### GetState

`func (o *WorkloadUpdateReport) GetState() WorkloadUpdateReportState`

GetState returns the State field if non-nil, zero value otherwise.

### GetStateOk

`func (o *WorkloadUpdateReport) GetStateOk() (*WorkloadUpdateReportState, bool)`

GetStateOk returns a tuple with the State field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetState

`func (o *WorkloadUpdateReport) SetState(v WorkloadUpdateReportState)`

SetState sets State field to given value.


### GetReason

`func (o *WorkloadUpdateReport) GetReason() string`

GetReason returns the Reason field if non-nil, zero value otherwise.

### GetReasonOk

`func (o *WorkloadUpdateReport) GetReasonOk() (*string, bool)`

GetReasonOk returns a tuple with the Reason field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetReason

`func (o *WorkloadUpdateReport) SetReason(v string)`

SetReason sets Reason field to given value.

### HasReason

`func (o *WorkloadUpdateReport) HasReason() bool`

HasReason returns a boolean if a field has been set.

### GetMessage

`func (o *WorkloadUpdateReport) GetMessage() string`

GetMessage returns the Message field if non-nil, zero value otherwise.

### GetMessageOk

`func (o *WorkloadUpdateReport) GetMessageOk() (*string, bool)`

GetMessageOk returns a tuple with the Message field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMessage

`func (o *WorkloadUpdateReport) SetMessage(v string)`

SetMessage sets Message field to given value.

### HasMessage

`func (o *WorkloadUpdateReport) HasMessage() bool`

HasMessage returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


