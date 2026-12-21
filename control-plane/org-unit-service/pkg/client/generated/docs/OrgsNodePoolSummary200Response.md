# OrgsNodePoolSummary200Response

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**OrgUnitsNodepoolSummary** | [**[]OrgUnitsNodepoolSummaryInner**](OrgUnitsNodepoolSummaryInner.md) | Projects/departments in this node pool that match the requested summary type | 
**Scheduling** | Pointer to [**NullableNodePoolSchedulingSummary**](NodePoolSchedulingSummary.md) |  | [optional] 

## Methods

### NewOrgsNodePoolSummary200Response

`func NewOrgsNodePoolSummary200Response(orgUnitsNodepoolSummary []OrgUnitsNodepoolSummaryInner, ) *OrgsNodePoolSummary200Response`

NewOrgsNodePoolSummary200Response instantiates a new OrgsNodePoolSummary200Response object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewOrgsNodePoolSummary200ResponseWithDefaults

`func NewOrgsNodePoolSummary200ResponseWithDefaults() *OrgsNodePoolSummary200Response`

NewOrgsNodePoolSummary200ResponseWithDefaults instantiates a new OrgsNodePoolSummary200Response object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetOrgUnitsNodepoolSummary

`func (o *OrgsNodePoolSummary200Response) GetOrgUnitsNodepoolSummary() []OrgUnitsNodepoolSummaryInner`

GetOrgUnitsNodepoolSummary returns the OrgUnitsNodepoolSummary field if non-nil, zero value otherwise.

### GetOrgUnitsNodepoolSummaryOk

`func (o *OrgsNodePoolSummary200Response) GetOrgUnitsNodepoolSummaryOk() (*[]OrgUnitsNodepoolSummaryInner, bool)`

GetOrgUnitsNodepoolSummaryOk returns a tuple with the OrgUnitsNodepoolSummary field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetOrgUnitsNodepoolSummary

`func (o *OrgsNodePoolSummary200Response) SetOrgUnitsNodepoolSummary(v []OrgUnitsNodepoolSummaryInner)`

SetOrgUnitsNodepoolSummary sets OrgUnitsNodepoolSummary field to given value.


### GetScheduling

`func (o *OrgsNodePoolSummary200Response) GetScheduling() NodePoolSchedulingSummary`

GetScheduling returns the Scheduling field if non-nil, zero value otherwise.

### GetSchedulingOk

`func (o *OrgsNodePoolSummary200Response) GetSchedulingOk() (*NodePoolSchedulingSummary, bool)`

GetSchedulingOk returns a tuple with the Scheduling field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetScheduling

`func (o *OrgsNodePoolSummary200Response) SetScheduling(v NodePoolSchedulingSummary)`

SetScheduling sets Scheduling field to given value.

### HasScheduling

`func (o *OrgsNodePoolSummary200Response) HasScheduling() bool`

HasScheduling returns a boolean if a field has been set.

### SetSchedulingNil

`func (o *OrgsNodePoolSummary200Response) SetSchedulingNil(b bool)`

 SetSchedulingNil sets the value for Scheduling to be an explicit nil

### UnsetScheduling
`func (o *OrgsNodePoolSummary200Response) UnsetScheduling()`

UnsetScheduling ensures that no value is present for Scheduling, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


