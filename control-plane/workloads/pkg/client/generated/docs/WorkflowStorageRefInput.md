# WorkflowStorageRefInput

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Group** | Pointer to **NullableString** | The group of the task whose output the task reads. It must be a group that the task&#39;s group depends on, directly or through other groups. Either &#x60;group&#x60; or &#x60;directory&#x60; must be set. | [optional] 
**Task** | Pointer to **NullableString** | The task whose output the task reads, which must have an output in the same storage. It can be omitted when the group has a single task. | [optional] 
**Directory** | Pointer to **NullableString** | A directory in the storage&#39;s bucket that the task reads, instead of the output of another task of the workflow. It is a path from the root of the bucket, such as a dataset&#39;s directory, or the output of a task of an earlier workflow, which is in &lt;namespace&gt;/&lt;workflow&gt;/&lt;group&gt;/&lt;task&gt;/&lt;replica&gt;. Currently, only a single replica is supported, and its number is 0. Only a directory can be read, not a single file, and the task fails before it starts if the directory doesn&#39;t exist. Either &#x60;group&#x60; or &#x60;directory&#x60; must be set. | [optional] 
**MountPath** | Pointer to **NullableString** | The path of the folder in the task&#39;s container. (mandatory) | [optional] 

## Methods

### NewWorkflowStorageRefInput

`func NewWorkflowStorageRefInput() *WorkflowStorageRefInput`

NewWorkflowStorageRefInput instantiates a new WorkflowStorageRefInput object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkflowStorageRefInputWithDefaults

`func NewWorkflowStorageRefInputWithDefaults() *WorkflowStorageRefInput`

NewWorkflowStorageRefInputWithDefaults instantiates a new WorkflowStorageRefInput object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetGroup

`func (o *WorkflowStorageRefInput) GetGroup() string`

GetGroup returns the Group field if non-nil, zero value otherwise.

### GetGroupOk

`func (o *WorkflowStorageRefInput) GetGroupOk() (*string, bool)`

GetGroupOk returns a tuple with the Group field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetGroup

`func (o *WorkflowStorageRefInput) SetGroup(v string)`

SetGroup sets Group field to given value.

### HasGroup

`func (o *WorkflowStorageRefInput) HasGroup() bool`

HasGroup returns a boolean if a field has been set.

### SetGroupNil

`func (o *WorkflowStorageRefInput) SetGroupNil(b bool)`

 SetGroupNil sets the value for Group to be an explicit nil

### UnsetGroup
`func (o *WorkflowStorageRefInput) UnsetGroup()`

UnsetGroup ensures that no value is present for Group, not even an explicit nil
### GetTask

`func (o *WorkflowStorageRefInput) GetTask() string`

GetTask returns the Task field if non-nil, zero value otherwise.

### GetTaskOk

`func (o *WorkflowStorageRefInput) GetTaskOk() (*string, bool)`

GetTaskOk returns a tuple with the Task field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetTask

`func (o *WorkflowStorageRefInput) SetTask(v string)`

SetTask sets Task field to given value.

### HasTask

`func (o *WorkflowStorageRefInput) HasTask() bool`

HasTask returns a boolean if a field has been set.

### SetTaskNil

`func (o *WorkflowStorageRefInput) SetTaskNil(b bool)`

 SetTaskNil sets the value for Task to be an explicit nil

### UnsetTask
`func (o *WorkflowStorageRefInput) UnsetTask()`

UnsetTask ensures that no value is present for Task, not even an explicit nil
### GetDirectory

`func (o *WorkflowStorageRefInput) GetDirectory() string`

GetDirectory returns the Directory field if non-nil, zero value otherwise.

### GetDirectoryOk

`func (o *WorkflowStorageRefInput) GetDirectoryOk() (*string, bool)`

GetDirectoryOk returns a tuple with the Directory field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDirectory

`func (o *WorkflowStorageRefInput) SetDirectory(v string)`

SetDirectory sets Directory field to given value.

### HasDirectory

`func (o *WorkflowStorageRefInput) HasDirectory() bool`

HasDirectory returns a boolean if a field has been set.

### SetDirectoryNil

`func (o *WorkflowStorageRefInput) SetDirectoryNil(b bool)`

 SetDirectoryNil sets the value for Directory to be an explicit nil

### UnsetDirectory
`func (o *WorkflowStorageRefInput) UnsetDirectory()`

UnsetDirectory ensures that no value is present for Directory, not even an explicit nil
### GetMountPath

`func (o *WorkflowStorageRefInput) GetMountPath() string`

GetMountPath returns the MountPath field if non-nil, zero value otherwise.

### GetMountPathOk

`func (o *WorkflowStorageRefInput) GetMountPathOk() (*string, bool)`

GetMountPathOk returns a tuple with the MountPath field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMountPath

`func (o *WorkflowStorageRefInput) SetMountPath(v string)`

SetMountPath sets MountPath field to given value.

### HasMountPath

`func (o *WorkflowStorageRefInput) HasMountPath() bool`

HasMountPath returns a boolean if a field has been set.

### SetMountPathNil

`func (o *WorkflowStorageRefInput) SetMountPathNil(b bool)`

 SetMountPathNil sets the value for MountPath to be an explicit nil

### UnsetMountPath
`func (o *WorkflowStorageRefInput) UnsetMountPath()`

UnsetMountPath ensures that no value is present for MountPath, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


