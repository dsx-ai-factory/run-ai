# NodeSummary

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Name** | **string** | The name of the node. | 
**NodePoolId** | **string** | The NodePool id | [readonly] 

## Methods

### NewNodeSummary

`func NewNodeSummary(name string, nodePoolId string, ) *NodeSummary`

NewNodeSummary instantiates a new NodeSummary object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewNodeSummaryWithDefaults

`func NewNodeSummaryWithDefaults() *NodeSummary`

NewNodeSummaryWithDefaults instantiates a new NodeSummary object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetName

`func (o *NodeSummary) GetName() string`

GetName returns the Name field if non-nil, zero value otherwise.

### GetNameOk

`func (o *NodeSummary) GetNameOk() (*string, bool)`

GetNameOk returns a tuple with the Name field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetName

`func (o *NodeSummary) SetName(v string)`

SetName sets Name field to given value.


### GetNodePoolId

`func (o *NodeSummary) GetNodePoolId() string`

GetNodePoolId returns the NodePoolId field if non-nil, zero value otherwise.

### GetNodePoolIdOk

`func (o *NodeSummary) GetNodePoolIdOk() (*string, bool)`

GetNodePoolIdOk returns a tuple with the NodePoolId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetNodePoolId

`func (o *NodeSummary) SetNodePoolId(v string)`

SetNodePoolId sets NodePoolId field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


