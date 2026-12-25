# NodePoolSchedulingSummary

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**HasQuota** | Pointer to **bool** | A resource matches HAS_QUOTA, including CPU or memory quota or limits. | [optional] 
**HasGpuQuota** | Pointer to **bool** | A GPU quota is nonzero, including unlimited quota. Use when CPU quota is disabled. | [optional] 
**HasLimit** | Pointer to **bool** | A resource matches HAS_LIMIT across GPU, CPU and memory. | [optional] 
**HasGpuLimit** | Pointer to **bool** | A GPU limit is set, including zero. Use when CPU quota is disabled. | [optional] 
**HasNonDefaultRank** | Pointer to **bool** | A rank recognized by the scheduler differs from the default rank. | [optional] 

## Methods

### NewNodePoolSchedulingSummary

`func NewNodePoolSchedulingSummary() *NodePoolSchedulingSummary`

NewNodePoolSchedulingSummary instantiates a new NodePoolSchedulingSummary object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewNodePoolSchedulingSummaryWithDefaults

`func NewNodePoolSchedulingSummaryWithDefaults() *NodePoolSchedulingSummary`

NewNodePoolSchedulingSummaryWithDefaults instantiates a new NodePoolSchedulingSummary object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetHasQuota

`func (o *NodePoolSchedulingSummary) GetHasQuota() bool`

GetHasQuota returns the HasQuota field if non-nil, zero value otherwise.

### GetHasQuotaOk

`func (o *NodePoolSchedulingSummary) GetHasQuotaOk() (*bool, bool)`

GetHasQuotaOk returns a tuple with the HasQuota field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHasQuota

`func (o *NodePoolSchedulingSummary) SetHasQuota(v bool)`

SetHasQuota sets HasQuota field to given value.

### HasHasQuota

`func (o *NodePoolSchedulingSummary) HasHasQuota() bool`

HasHasQuota returns a boolean if a field has been set.

### GetHasGpuQuota

`func (o *NodePoolSchedulingSummary) GetHasGpuQuota() bool`

GetHasGpuQuota returns the HasGpuQuota field if non-nil, zero value otherwise.

### GetHasGpuQuotaOk

`func (o *NodePoolSchedulingSummary) GetHasGpuQuotaOk() (*bool, bool)`

GetHasGpuQuotaOk returns a tuple with the HasGpuQuota field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHasGpuQuota

`func (o *NodePoolSchedulingSummary) SetHasGpuQuota(v bool)`

SetHasGpuQuota sets HasGpuQuota field to given value.

### HasHasGpuQuota

`func (o *NodePoolSchedulingSummary) HasHasGpuQuota() bool`

HasHasGpuQuota returns a boolean if a field has been set.

### GetHasLimit

`func (o *NodePoolSchedulingSummary) GetHasLimit() bool`

GetHasLimit returns the HasLimit field if non-nil, zero value otherwise.

### GetHasLimitOk

`func (o *NodePoolSchedulingSummary) GetHasLimitOk() (*bool, bool)`

GetHasLimitOk returns a tuple with the HasLimit field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHasLimit

`func (o *NodePoolSchedulingSummary) SetHasLimit(v bool)`

SetHasLimit sets HasLimit field to given value.

### HasHasLimit

`func (o *NodePoolSchedulingSummary) HasHasLimit() bool`

HasHasLimit returns a boolean if a field has been set.

### GetHasGpuLimit

`func (o *NodePoolSchedulingSummary) GetHasGpuLimit() bool`

GetHasGpuLimit returns the HasGpuLimit field if non-nil, zero value otherwise.

### GetHasGpuLimitOk

`func (o *NodePoolSchedulingSummary) GetHasGpuLimitOk() (*bool, bool)`

GetHasGpuLimitOk returns a tuple with the HasGpuLimit field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHasGpuLimit

`func (o *NodePoolSchedulingSummary) SetHasGpuLimit(v bool)`

SetHasGpuLimit sets HasGpuLimit field to given value.

### HasHasGpuLimit

`func (o *NodePoolSchedulingSummary) HasHasGpuLimit() bool`

HasHasGpuLimit returns a boolean if a field has been set.

### GetHasNonDefaultRank

`func (o *NodePoolSchedulingSummary) GetHasNonDefaultRank() bool`

GetHasNonDefaultRank returns the HasNonDefaultRank field if non-nil, zero value otherwise.

### GetHasNonDefaultRankOk

`func (o *NodePoolSchedulingSummary) GetHasNonDefaultRankOk() (*bool, bool)`

GetHasNonDefaultRankOk returns a tuple with the HasNonDefaultRank field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetHasNonDefaultRank

`func (o *NodePoolSchedulingSummary) SetHasNonDefaultRank(v bool)`

SetHasNonDefaultRank sets HasNonDefaultRank field to given value.

### HasHasNonDefaultRank

`func (o *NodePoolSchedulingSummary) HasHasNonDefaultRank() bool`

HasHasNonDefaultRank returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


