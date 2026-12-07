# WorkloadUpdateReport

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**RunnerUid** | **string** |  | 
**UpdateCount** | **int64** |  | 
**Generation** | **int64** |  | 
**BaseGeneration** | Pointer to **NullableInt64** | WorkloadRunner generation replaced by the agent, or zero on creation. | [optional] 
**State** | [**WorkloadUpdateReportState**](WorkloadUpdateReportState.md) |  | 
**Reason** | Pointer to **string** |  | [optional] 
**Message** | Pointer to **string** |  | [optional] 
**LastReconcile** | Pointer to [**NullableWorkloadUpdateCondition**](WorkloadUpdateCondition.md) |  | [optional] 
**Prerequisites** | Pointer to [**NullableWorkloadUpdateCondition**](WorkloadUpdateCondition.md) |  | [optional] 
**Issues** | Pointer to [**[]WorkloadUpdateIssue**](WorkloadUpdateIssue.md) |  | [optional] 

## Methods

### NewWorkloadUpdateReport

`func NewWorkloadUpdateReport(runnerUid string, updateCount int64, generation int64, state WorkloadUpdateReportState, ) *WorkloadUpdateReport`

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


### GetGeneration

`func (o *WorkloadUpdateReport) GetGeneration() int64`

GetGeneration returns the Generation field if non-nil, zero value otherwise.

### GetGenerationOk

`func (o *WorkloadUpdateReport) GetGenerationOk() (*int64, bool)`

GetGenerationOk returns a tuple with the Generation field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetGeneration

`func (o *WorkloadUpdateReport) SetGeneration(v int64)`

SetGeneration sets Generation field to given value.


### GetBaseGeneration

`func (o *WorkloadUpdateReport) GetBaseGeneration() int64`

GetBaseGeneration returns the BaseGeneration field if non-nil, zero value otherwise.

### GetBaseGenerationOk

`func (o *WorkloadUpdateReport) GetBaseGenerationOk() (*int64, bool)`

GetBaseGenerationOk returns a tuple with the BaseGeneration field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBaseGeneration

`func (o *WorkloadUpdateReport) SetBaseGeneration(v int64)`

SetBaseGeneration sets BaseGeneration field to given value.

### HasBaseGeneration

`func (o *WorkloadUpdateReport) HasBaseGeneration() bool`

HasBaseGeneration returns a boolean if a field has been set.

### SetBaseGenerationNil

`func (o *WorkloadUpdateReport) SetBaseGenerationNil(b bool)`

 SetBaseGenerationNil sets the value for BaseGeneration to be an explicit nil

### UnsetBaseGeneration
`func (o *WorkloadUpdateReport) UnsetBaseGeneration()`

UnsetBaseGeneration ensures that no value is present for BaseGeneration, not even an explicit nil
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

### GetLastReconcile

`func (o *WorkloadUpdateReport) GetLastReconcile() WorkloadUpdateCondition`

GetLastReconcile returns the LastReconcile field if non-nil, zero value otherwise.

### GetLastReconcileOk

`func (o *WorkloadUpdateReport) GetLastReconcileOk() (*WorkloadUpdateCondition, bool)`

GetLastReconcileOk returns a tuple with the LastReconcile field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetLastReconcile

`func (o *WorkloadUpdateReport) SetLastReconcile(v WorkloadUpdateCondition)`

SetLastReconcile sets LastReconcile field to given value.

### HasLastReconcile

`func (o *WorkloadUpdateReport) HasLastReconcile() bool`

HasLastReconcile returns a boolean if a field has been set.

### SetLastReconcileNil

`func (o *WorkloadUpdateReport) SetLastReconcileNil(b bool)`

 SetLastReconcileNil sets the value for LastReconcile to be an explicit nil

### UnsetLastReconcile
`func (o *WorkloadUpdateReport) UnsetLastReconcile()`

UnsetLastReconcile ensures that no value is present for LastReconcile, not even an explicit nil
### GetPrerequisites

`func (o *WorkloadUpdateReport) GetPrerequisites() WorkloadUpdateCondition`

GetPrerequisites returns the Prerequisites field if non-nil, zero value otherwise.

### GetPrerequisitesOk

`func (o *WorkloadUpdateReport) GetPrerequisitesOk() (*WorkloadUpdateCondition, bool)`

GetPrerequisitesOk returns a tuple with the Prerequisites field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPrerequisites

`func (o *WorkloadUpdateReport) SetPrerequisites(v WorkloadUpdateCondition)`

SetPrerequisites sets Prerequisites field to given value.

### HasPrerequisites

`func (o *WorkloadUpdateReport) HasPrerequisites() bool`

HasPrerequisites returns a boolean if a field has been set.

### SetPrerequisitesNil

`func (o *WorkloadUpdateReport) SetPrerequisitesNil(b bool)`

 SetPrerequisitesNil sets the value for Prerequisites to be an explicit nil

### UnsetPrerequisites
`func (o *WorkloadUpdateReport) UnsetPrerequisites()`

UnsetPrerequisites ensures that no value is present for Prerequisites, not even an explicit nil
### GetIssues

`func (o *WorkloadUpdateReport) GetIssues() []WorkloadUpdateIssue`

GetIssues returns the Issues field if non-nil, zero value otherwise.

### GetIssuesOk

`func (o *WorkloadUpdateReport) GetIssuesOk() (*[]WorkloadUpdateIssue, bool)`

GetIssuesOk returns a tuple with the Issues field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetIssues

`func (o *WorkloadUpdateReport) SetIssues(v []WorkloadUpdateIssue)`

SetIssues sets Issues field to given value.

### HasIssues

`func (o *WorkloadUpdateReport) HasIssues() bool`

HasIssues returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


