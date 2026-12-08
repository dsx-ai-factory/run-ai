# WorkflowProgressSyncResponse

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**SuccessfullySyncedWorkloads** | **[]string** |  | 
**FailedWorkloads** | **[]string** | The workflows whose progress wasn&#39;t synced, such as workflows that aren&#39;t in the control plane yet. | 

## Methods

### NewWorkflowProgressSyncResponse

`func NewWorkflowProgressSyncResponse(successfullySyncedWorkloads []string, failedWorkloads []string, ) *WorkflowProgressSyncResponse`

NewWorkflowProgressSyncResponse instantiates a new WorkflowProgressSyncResponse object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkflowProgressSyncResponseWithDefaults

`func NewWorkflowProgressSyncResponseWithDefaults() *WorkflowProgressSyncResponse`

NewWorkflowProgressSyncResponseWithDefaults instantiates a new WorkflowProgressSyncResponse object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetSuccessfullySyncedWorkloads

`func (o *WorkflowProgressSyncResponse) GetSuccessfullySyncedWorkloads() []string`

GetSuccessfullySyncedWorkloads returns the SuccessfullySyncedWorkloads field if non-nil, zero value otherwise.

### GetSuccessfullySyncedWorkloadsOk

`func (o *WorkflowProgressSyncResponse) GetSuccessfullySyncedWorkloadsOk() (*[]string, bool)`

GetSuccessfullySyncedWorkloadsOk returns a tuple with the SuccessfullySyncedWorkloads field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSuccessfullySyncedWorkloads

`func (o *WorkflowProgressSyncResponse) SetSuccessfullySyncedWorkloads(v []string)`

SetSuccessfullySyncedWorkloads sets SuccessfullySyncedWorkloads field to given value.


### GetFailedWorkloads

`func (o *WorkflowProgressSyncResponse) GetFailedWorkloads() []string`

GetFailedWorkloads returns the FailedWorkloads field if non-nil, zero value otherwise.

### GetFailedWorkloadsOk

`func (o *WorkflowProgressSyncResponse) GetFailedWorkloadsOk() (*[]string, bool)`

GetFailedWorkloadsOk returns a tuple with the FailedWorkloads field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetFailedWorkloads

`func (o *WorkflowProgressSyncResponse) SetFailedWorkloads(v []string)`

SetFailedWorkloads sets FailedWorkloads field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


