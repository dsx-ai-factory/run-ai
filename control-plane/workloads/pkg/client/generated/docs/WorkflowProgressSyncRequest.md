# WorkflowProgressSyncRequest

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**WorkloadId** | **string** | The ID of the workflow. | 
**Entries** | [**[]WorkflowProgressEntry**](WorkflowProgressEntry.md) | All the entries of the workflow. The workflow&#39;s entries that aren&#39;t sent are deleted. | 

## Methods

### NewWorkflowProgressSyncRequest

`func NewWorkflowProgressSyncRequest(workloadId string, entries []WorkflowProgressEntry, ) *WorkflowProgressSyncRequest`

NewWorkflowProgressSyncRequest instantiates a new WorkflowProgressSyncRequest object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkflowProgressSyncRequestWithDefaults

`func NewWorkflowProgressSyncRequestWithDefaults() *WorkflowProgressSyncRequest`

NewWorkflowProgressSyncRequestWithDefaults instantiates a new WorkflowProgressSyncRequest object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetWorkloadId

`func (o *WorkflowProgressSyncRequest) GetWorkloadId() string`

GetWorkloadId returns the WorkloadId field if non-nil, zero value otherwise.

### GetWorkloadIdOk

`func (o *WorkflowProgressSyncRequest) GetWorkloadIdOk() (*string, bool)`

GetWorkloadIdOk returns a tuple with the WorkloadId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkloadId

`func (o *WorkflowProgressSyncRequest) SetWorkloadId(v string)`

SetWorkloadId sets WorkloadId field to given value.


### GetEntries

`func (o *WorkflowProgressSyncRequest) GetEntries() []WorkflowProgressEntry`

GetEntries returns the Entries field if non-nil, zero value otherwise.

### GetEntriesOk

`func (o *WorkflowProgressSyncRequest) GetEntriesOk() (*[]WorkflowProgressEntry, bool)`

GetEntriesOk returns a tuple with the Entries field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEntries

`func (o *WorkflowProgressSyncRequest) SetEntries(v []WorkflowProgressEntry)`

SetEntries sets Entries field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


