# NodePoolResourcesRankSum

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Rank** | **string** | The rank the scheduler uses. A stored rank it doesn&#39;t know is counted in the default rank. | 
**Count** | **int64** | The number of rows in the rank. | 
**WeightsSum** | **float64** | The rank&#39;s sum of GPU over-quota weights, counted as in the total. | 
**DeservedSum** | **float64** | The rank&#39;s sum of guaranteed GPU quotas, or -1 when any of them is unlimited. | 

## Methods

### NewNodePoolResourcesRankSum

`func NewNodePoolResourcesRankSum(rank string, count int64, weightsSum float64, deservedSum float64, ) *NodePoolResourcesRankSum`

NewNodePoolResourcesRankSum instantiates a new NodePoolResourcesRankSum object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewNodePoolResourcesRankSumWithDefaults

`func NewNodePoolResourcesRankSumWithDefaults() *NodePoolResourcesRankSum`

NewNodePoolResourcesRankSumWithDefaults instantiates a new NodePoolResourcesRankSum object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetRank

`func (o *NodePoolResourcesRankSum) GetRank() string`

GetRank returns the Rank field if non-nil, zero value otherwise.

### GetRankOk

`func (o *NodePoolResourcesRankSum) GetRankOk() (*string, bool)`

GetRankOk returns a tuple with the Rank field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRank

`func (o *NodePoolResourcesRankSum) SetRank(v string)`

SetRank sets Rank field to given value.


### GetCount

`func (o *NodePoolResourcesRankSum) GetCount() int64`

GetCount returns the Count field if non-nil, zero value otherwise.

### GetCountOk

`func (o *NodePoolResourcesRankSum) GetCountOk() (*int64, bool)`

GetCountOk returns a tuple with the Count field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetCount

`func (o *NodePoolResourcesRankSum) SetCount(v int64)`

SetCount sets Count field to given value.


### GetWeightsSum

`func (o *NodePoolResourcesRankSum) GetWeightsSum() float64`

GetWeightsSum returns the WeightsSum field if non-nil, zero value otherwise.

### GetWeightsSumOk

`func (o *NodePoolResourcesRankSum) GetWeightsSumOk() (*float64, bool)`

GetWeightsSumOk returns a tuple with the WeightsSum field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWeightsSum

`func (o *NodePoolResourcesRankSum) SetWeightsSum(v float64)`

SetWeightsSum sets WeightsSum field to given value.


### GetDeservedSum

`func (o *NodePoolResourcesRankSum) GetDeservedSum() float64`

GetDeservedSum returns the DeservedSum field if non-nil, zero value otherwise.

### GetDeservedSumOk

`func (o *NodePoolResourcesRankSum) GetDeservedSumOk() (*float64, bool)`

GetDeservedSumOk returns a tuple with the DeservedSum field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDeservedSum

`func (o *NodePoolResourcesRankSum) SetDeservedSum(v float64)`

SetDeservedSum sets DeservedSum field to given value.



[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


