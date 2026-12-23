# WorkflowProgressEntry

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Path** | **string** | The name of the entry&#39;s group, then the number of an attempt in parentheses, then the name of a task after a dot. A group&#39;s path is its name, such as train. An attempt&#39;s path adds the attempt&#39;s number, which starts at 1, such as train(1), and is the same as the attempt field, which only an attempt&#39;s entry has. A task&#39;s path adds the task&#39;s name to its attempt&#39;s path, such as train(1).worker, and a task that has no attempt yet has no number in its path, such as train.worker.  | 
**Type** | [**WorkflowProgressEntryType**](WorkflowProgressEntryType.md) |  | 
**Name** | **string** | The name of the group or the task. An attempt has the name of its group. | 
**ParentPath** | Pointer to **NullableString** | The path of the group of an attempt, or of the attempt of a task. A task that has no attempt yet has its group as its parent.  | [optional] 
**DependsOn** | Pointer to **[]string** | The paths of the groups that a group depends on, which are the groups&#39; names. | [optional] 
**Attempt** | Pointer to **NullableInt32** | The number of an attempt, starting at 1. | [optional] 
**Status** | [**WorkflowProgressEntryStatus**](WorkflowProgressEntryStatus.md) |  | 
**Message** | Pointer to **NullableString** | The reason for the status, if any. | [optional] 
**StartedAt** | Pointer to **NullableTime** | The time that the entry started. | [optional] 
**FinishedAt** | Pointer to **NullableTime** | The time that the entry ended. | [optional] 
**PodId** | Pointer to **NullableString** | The ID of the pod of a task. Each attempt of a task is also a workload of its own, whose ID is the ID of its pod.  | [optional] 
**NodeName** | Pointer to **NullableString** | The name of the node that the pod of a task runs on. | [optional] 
**ExitCode** | Pointer to **NullableInt32** | The exit code of a task&#39;s command. | [optional] 
**Action** | Pointer to **NullableString** | The action that a task&#39;s exit code asks for. COMPLETE - the exit code is 0 or one of the task&#39;s successExitCodes. RESCHEDULE - the exit code is one of the task&#39;s retry.onExitCodes, or the task was stopped, such as when it was preempted, so it&#39;s retried while it has retries left. FAIL - any other exit code.  | [optional] 

## Methods

### NewWorkflowProgressEntry

`func NewWorkflowProgressEntry(path string, type_ WorkflowProgressEntryType, name string, status WorkflowProgressEntryStatus, ) *WorkflowProgressEntry`

NewWorkflowProgressEntry instantiates a new WorkflowProgressEntry object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkflowProgressEntryWithDefaults

`func NewWorkflowProgressEntryWithDefaults() *WorkflowProgressEntry`

NewWorkflowProgressEntryWithDefaults instantiates a new WorkflowProgressEntry object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetPath

`func (o *WorkflowProgressEntry) GetPath() string`

GetPath returns the Path field if non-nil, zero value otherwise.

### GetPathOk

`func (o *WorkflowProgressEntry) GetPathOk() (*string, bool)`

GetPathOk returns a tuple with the Path field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPath

`func (o *WorkflowProgressEntry) SetPath(v string)`

SetPath sets Path field to given value.


### GetType

`func (o *WorkflowProgressEntry) GetType() WorkflowProgressEntryType`

GetType returns the Type field if non-nil, zero value otherwise.

### GetTypeOk

`func (o *WorkflowProgressEntry) GetTypeOk() (*WorkflowProgressEntryType, bool)`

GetTypeOk returns a tuple with the Type field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetType

`func (o *WorkflowProgressEntry) SetType(v WorkflowProgressEntryType)`

SetType sets Type field to given value.


### GetName

`func (o *WorkflowProgressEntry) GetName() string`

GetName returns the Name field if non-nil, zero value otherwise.

### GetNameOk

`func (o *WorkflowProgressEntry) GetNameOk() (*string, bool)`

GetNameOk returns a tuple with the Name field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetName

`func (o *WorkflowProgressEntry) SetName(v string)`

SetName sets Name field to given value.


### GetParentPath

`func (o *WorkflowProgressEntry) GetParentPath() string`

GetParentPath returns the ParentPath field if non-nil, zero value otherwise.

### GetParentPathOk

`func (o *WorkflowProgressEntry) GetParentPathOk() (*string, bool)`

GetParentPathOk returns a tuple with the ParentPath field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetParentPath

`func (o *WorkflowProgressEntry) SetParentPath(v string)`

SetParentPath sets ParentPath field to given value.

### HasParentPath

`func (o *WorkflowProgressEntry) HasParentPath() bool`

HasParentPath returns a boolean if a field has been set.

### SetParentPathNil

`func (o *WorkflowProgressEntry) SetParentPathNil(b bool)`

 SetParentPathNil sets the value for ParentPath to be an explicit nil

### UnsetParentPath
`func (o *WorkflowProgressEntry) UnsetParentPath()`

UnsetParentPath ensures that no value is present for ParentPath, not even an explicit nil
### GetDependsOn

`func (o *WorkflowProgressEntry) GetDependsOn() []string`

GetDependsOn returns the DependsOn field if non-nil, zero value otherwise.

### GetDependsOnOk

`func (o *WorkflowProgressEntry) GetDependsOnOk() (*[]string, bool)`

GetDependsOnOk returns a tuple with the DependsOn field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDependsOn

`func (o *WorkflowProgressEntry) SetDependsOn(v []string)`

SetDependsOn sets DependsOn field to given value.

### HasDependsOn

`func (o *WorkflowProgressEntry) HasDependsOn() bool`

HasDependsOn returns a boolean if a field has been set.

### SetDependsOnNil

`func (o *WorkflowProgressEntry) SetDependsOnNil(b bool)`

 SetDependsOnNil sets the value for DependsOn to be an explicit nil

### UnsetDependsOn
`func (o *WorkflowProgressEntry) UnsetDependsOn()`

UnsetDependsOn ensures that no value is present for DependsOn, not even an explicit nil
### GetAttempt

`func (o *WorkflowProgressEntry) GetAttempt() int32`

GetAttempt returns the Attempt field if non-nil, zero value otherwise.

### GetAttemptOk

`func (o *WorkflowProgressEntry) GetAttemptOk() (*int32, bool)`

GetAttemptOk returns a tuple with the Attempt field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAttempt

`func (o *WorkflowProgressEntry) SetAttempt(v int32)`

SetAttempt sets Attempt field to given value.

### HasAttempt

`func (o *WorkflowProgressEntry) HasAttempt() bool`

HasAttempt returns a boolean if a field has been set.

### SetAttemptNil

`func (o *WorkflowProgressEntry) SetAttemptNil(b bool)`

 SetAttemptNil sets the value for Attempt to be an explicit nil

### UnsetAttempt
`func (o *WorkflowProgressEntry) UnsetAttempt()`

UnsetAttempt ensures that no value is present for Attempt, not even an explicit nil
### GetStatus

`func (o *WorkflowProgressEntry) GetStatus() WorkflowProgressEntryStatus`

GetStatus returns the Status field if non-nil, zero value otherwise.

### GetStatusOk

`func (o *WorkflowProgressEntry) GetStatusOk() (*WorkflowProgressEntryStatus, bool)`

GetStatusOk returns a tuple with the Status field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStatus

`func (o *WorkflowProgressEntry) SetStatus(v WorkflowProgressEntryStatus)`

SetStatus sets Status field to given value.


### GetMessage

`func (o *WorkflowProgressEntry) GetMessage() string`

GetMessage returns the Message field if non-nil, zero value otherwise.

### GetMessageOk

`func (o *WorkflowProgressEntry) GetMessageOk() (*string, bool)`

GetMessageOk returns a tuple with the Message field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMessage

`func (o *WorkflowProgressEntry) SetMessage(v string)`

SetMessage sets Message field to given value.

### HasMessage

`func (o *WorkflowProgressEntry) HasMessage() bool`

HasMessage returns a boolean if a field has been set.

### SetMessageNil

`func (o *WorkflowProgressEntry) SetMessageNil(b bool)`

 SetMessageNil sets the value for Message to be an explicit nil

### UnsetMessage
`func (o *WorkflowProgressEntry) UnsetMessage()`

UnsetMessage ensures that no value is present for Message, not even an explicit nil
### GetStartedAt

`func (o *WorkflowProgressEntry) GetStartedAt() time.Time`

GetStartedAt returns the StartedAt field if non-nil, zero value otherwise.

### GetStartedAtOk

`func (o *WorkflowProgressEntry) GetStartedAtOk() (*time.Time, bool)`

GetStartedAtOk returns a tuple with the StartedAt field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetStartedAt

`func (o *WorkflowProgressEntry) SetStartedAt(v time.Time)`

SetStartedAt sets StartedAt field to given value.

### HasStartedAt

`func (o *WorkflowProgressEntry) HasStartedAt() bool`

HasStartedAt returns a boolean if a field has been set.

### SetStartedAtNil

`func (o *WorkflowProgressEntry) SetStartedAtNil(b bool)`

 SetStartedAtNil sets the value for StartedAt to be an explicit nil

### UnsetStartedAt
`func (o *WorkflowProgressEntry) UnsetStartedAt()`

UnsetStartedAt ensures that no value is present for StartedAt, not even an explicit nil
### GetFinishedAt

`func (o *WorkflowProgressEntry) GetFinishedAt() time.Time`

GetFinishedAt returns the FinishedAt field if non-nil, zero value otherwise.

### GetFinishedAtOk

`func (o *WorkflowProgressEntry) GetFinishedAtOk() (*time.Time, bool)`

GetFinishedAtOk returns a tuple with the FinishedAt field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFinishedAt

`func (o *WorkflowProgressEntry) SetFinishedAt(v time.Time)`

SetFinishedAt sets FinishedAt field to given value.

### HasFinishedAt

`func (o *WorkflowProgressEntry) HasFinishedAt() bool`

HasFinishedAt returns a boolean if a field has been set.

### SetFinishedAtNil

`func (o *WorkflowProgressEntry) SetFinishedAtNil(b bool)`

 SetFinishedAtNil sets the value for FinishedAt to be an explicit nil

### UnsetFinishedAt
`func (o *WorkflowProgressEntry) UnsetFinishedAt()`

UnsetFinishedAt ensures that no value is present for FinishedAt, not even an explicit nil
### GetPodId

`func (o *WorkflowProgressEntry) GetPodId() string`

GetPodId returns the PodId field if non-nil, zero value otherwise.

### GetPodIdOk

`func (o *WorkflowProgressEntry) GetPodIdOk() (*string, bool)`

GetPodIdOk returns a tuple with the PodId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPodId

`func (o *WorkflowProgressEntry) SetPodId(v string)`

SetPodId sets PodId field to given value.

### HasPodId

`func (o *WorkflowProgressEntry) HasPodId() bool`

HasPodId returns a boolean if a field has been set.

### SetPodIdNil

`func (o *WorkflowProgressEntry) SetPodIdNil(b bool)`

 SetPodIdNil sets the value for PodId to be an explicit nil

### UnsetPodId
`func (o *WorkflowProgressEntry) UnsetPodId()`

UnsetPodId ensures that no value is present for PodId, not even an explicit nil
### GetNodeName

`func (o *WorkflowProgressEntry) GetNodeName() string`

GetNodeName returns the NodeName field if non-nil, zero value otherwise.

### GetNodeNameOk

`func (o *WorkflowProgressEntry) GetNodeNameOk() (*string, bool)`

GetNodeNameOk returns a tuple with the NodeName field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNodeName

`func (o *WorkflowProgressEntry) SetNodeName(v string)`

SetNodeName sets NodeName field to given value.

### HasNodeName

`func (o *WorkflowProgressEntry) HasNodeName() bool`

HasNodeName returns a boolean if a field has been set.

### SetNodeNameNil

`func (o *WorkflowProgressEntry) SetNodeNameNil(b bool)`

 SetNodeNameNil sets the value for NodeName to be an explicit nil

### UnsetNodeName
`func (o *WorkflowProgressEntry) UnsetNodeName()`

UnsetNodeName ensures that no value is present for NodeName, not even an explicit nil
### GetExitCode

`func (o *WorkflowProgressEntry) GetExitCode() int32`

GetExitCode returns the ExitCode field if non-nil, zero value otherwise.

### GetExitCodeOk

`func (o *WorkflowProgressEntry) GetExitCodeOk() (*int32, bool)`

GetExitCodeOk returns a tuple with the ExitCode field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetExitCode

`func (o *WorkflowProgressEntry) SetExitCode(v int32)`

SetExitCode sets ExitCode field to given value.

### HasExitCode

`func (o *WorkflowProgressEntry) HasExitCode() bool`

HasExitCode returns a boolean if a field has been set.

### SetExitCodeNil

`func (o *WorkflowProgressEntry) SetExitCodeNil(b bool)`

 SetExitCodeNil sets the value for ExitCode to be an explicit nil

### UnsetExitCode
`func (o *WorkflowProgressEntry) UnsetExitCode()`

UnsetExitCode ensures that no value is present for ExitCode, not even an explicit nil
### GetAction

`func (o *WorkflowProgressEntry) GetAction() string`

GetAction returns the Action field if non-nil, zero value otherwise.

### GetActionOk

`func (o *WorkflowProgressEntry) GetActionOk() (*string, bool)`

GetActionOk returns a tuple with the Action field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAction

`func (o *WorkflowProgressEntry) SetAction(v string)`

SetAction sets Action field to given value.

### HasAction

`func (o *WorkflowProgressEntry) HasAction() bool`

HasAction returns a boolean if a field has been set.

### SetActionNil

`func (o *WorkflowProgressEntry) SetActionNil(b bool)`

 SetActionNil sets the value for Action to be an explicit nil

### UnsetAction
`func (o *WorkflowProgressEntry) UnsetAction()`

UnsetAction ensures that no value is present for Action, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


