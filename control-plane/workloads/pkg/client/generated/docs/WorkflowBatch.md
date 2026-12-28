# WorkflowBatch

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Ids** | **[]string** |  | 
**Action** | [**WorkflowBatchAction**](WorkflowBatchAction.md) |  | 

## Methods

### NewWorkflowBatch

`func NewWorkflowBatch(ids []string, action WorkflowBatchAction, ) *WorkflowBatch`

NewWorkflowBatch instantiates a new WorkflowBatch object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkflowBatchWithDefaults

`func NewWorkflowBatchWithDefaults() *WorkflowBatch`

NewWorkflowBatchWithDefaults instantiates a new WorkflowBatch object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetIds

`func (o *WorkflowBatch) GetIds() []string`

GetIds returns the Ids field if non-nil, zero value otherwise.

### GetIdsOk

`func (o *WorkflowBatch) GetIdsOk() (*[]string, bool)`

GetIdsOk returns a tuple with the Ids field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetIds

`func (o *WorkflowBatch) SetIds(v []string)`

SetIds sets Ids field to given value.


### GetAction

`func (o *WorkflowBatch) GetAction() WorkflowBatchAction`

GetAction returns the Action field if non-nil, zero value otherwise.

### GetActionOk

`func (o *WorkflowBatch) GetActionOk() (*WorkflowBatchAction, bool)`

GetActionOk returns a tuple with the Action field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAction

`func (o *WorkflowBatch) SetAction(v WorkflowBatchAction)`

SetAction sets Action field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


