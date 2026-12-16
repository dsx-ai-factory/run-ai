# DepartmentSumResponse

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**WeightsSum** | **float64** | The sum of the GPU over-quota weights the scheduler uses. With adjustable weights, a weight that isn&#39;t set counts as 1 and a negative weight counts as 0. In a node pool with guaranteed quota and without adjustable weights, each weight follows the guaranteed GPU quota: a quota of 0 counts as 0.01, an unlimited quota counts as 0, and a quota that isn&#39;t set counts as 1. | 
**DeservedSum** | **float64** |  | 
**Ranks** | Pointer to [**[]NodePoolResourcesRankSum**](NodePoolResourcesRankSum.md) | The sums for each rank that has at least one row, or an empty list when no row matches. Returned only when groupBy is rank. | [optional] 

## Methods

### NewDepartmentSumResponse

`func NewDepartmentSumResponse(weightsSum float64, deservedSum float64, ) *DepartmentSumResponse`

NewDepartmentSumResponse instantiates a new DepartmentSumResponse object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewDepartmentSumResponseWithDefaults

`func NewDepartmentSumResponseWithDefaults() *DepartmentSumResponse`

NewDepartmentSumResponseWithDefaults instantiates a new DepartmentSumResponse object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetWeightsSum

`func (o *DepartmentSumResponse) GetWeightsSum() float64`

GetWeightsSum returns the WeightsSum field if non-nil, zero value otherwise.

### GetWeightsSumOk

`func (o *DepartmentSumResponse) GetWeightsSumOk() (*float64, bool)`

GetWeightsSumOk returns a tuple with the WeightsSum field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWeightsSum

`func (o *DepartmentSumResponse) SetWeightsSum(v float64)`

SetWeightsSum sets WeightsSum field to given value.


### GetDeservedSum

`func (o *DepartmentSumResponse) GetDeservedSum() float64`

GetDeservedSum returns the DeservedSum field if non-nil, zero value otherwise.

### GetDeservedSumOk

`func (o *DepartmentSumResponse) GetDeservedSumOk() (*float64, bool)`

GetDeservedSumOk returns a tuple with the DeservedSum field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDeservedSum

`func (o *DepartmentSumResponse) SetDeservedSum(v float64)`

SetDeservedSum sets DeservedSum field to given value.


### GetRanks

`func (o *DepartmentSumResponse) GetRanks() []NodePoolResourcesRankSum`

GetRanks returns the Ranks field if non-nil, zero value otherwise.

### GetRanksOk

`func (o *DepartmentSumResponse) GetRanksOk() (*[]NodePoolResourcesRankSum, bool)`

GetRanksOk returns a tuple with the Ranks field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRanks

`func (o *DepartmentSumResponse) SetRanks(v []NodePoolResourcesRankSum)`

SetRanks sets Ranks field to given value.

### HasRanks

`func (o *DepartmentSumResponse) HasRanks() bool`

HasRanks returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


