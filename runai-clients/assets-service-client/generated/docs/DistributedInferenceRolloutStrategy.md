# DistributedInferenceRolloutStrategy

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**MaxUnavailable** | Pointer to **NullableInt32** | The maximum number of replicas that can be unavailable during the update. If omitted while maxSurge is set, defaults to 1.  | [optional] 
**MaxSurge** | Pointer to **NullableInt32** | The maximum number of replicas that can be created above the desired number of replicas during the update. If omitted while maxUnavailable is set, defaults to 0.  | [optional] 

## Methods

### NewDistributedInferenceRolloutStrategy

`func NewDistributedInferenceRolloutStrategy() *DistributedInferenceRolloutStrategy`

NewDistributedInferenceRolloutStrategy instantiates a new DistributedInferenceRolloutStrategy object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewDistributedInferenceRolloutStrategyWithDefaults

`func NewDistributedInferenceRolloutStrategyWithDefaults() *DistributedInferenceRolloutStrategy`

NewDistributedInferenceRolloutStrategyWithDefaults instantiates a new DistributedInferenceRolloutStrategy object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetMaxUnavailable

`func (o *DistributedInferenceRolloutStrategy) GetMaxUnavailable() int32`

GetMaxUnavailable returns the MaxUnavailable field if non-nil, zero value otherwise.

### GetMaxUnavailableOk

`func (o *DistributedInferenceRolloutStrategy) GetMaxUnavailableOk() (*int32, bool)`

GetMaxUnavailableOk returns a tuple with the MaxUnavailable field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMaxUnavailable

`func (o *DistributedInferenceRolloutStrategy) SetMaxUnavailable(v int32)`

SetMaxUnavailable sets MaxUnavailable field to given value.

### HasMaxUnavailable

`func (o *DistributedInferenceRolloutStrategy) HasMaxUnavailable() bool`

HasMaxUnavailable returns a boolean if a field has been set.

### SetMaxUnavailableNil

`func (o *DistributedInferenceRolloutStrategy) SetMaxUnavailableNil(b bool)`

 SetMaxUnavailableNil sets the value for MaxUnavailable to be an explicit nil

### UnsetMaxUnavailable
`func (o *DistributedInferenceRolloutStrategy) UnsetMaxUnavailable()`

UnsetMaxUnavailable ensures that no value is present for MaxUnavailable, not even an explicit nil
### GetMaxSurge

`func (o *DistributedInferenceRolloutStrategy) GetMaxSurge() int32`

GetMaxSurge returns the MaxSurge field if non-nil, zero value otherwise.

### GetMaxSurgeOk

`func (o *DistributedInferenceRolloutStrategy) GetMaxSurgeOk() (*int32, bool)`

GetMaxSurgeOk returns a tuple with the MaxSurge field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetMaxSurge

`func (o *DistributedInferenceRolloutStrategy) SetMaxSurge(v int32)`

SetMaxSurge sets MaxSurge field to given value.

### HasMaxSurge

`func (o *DistributedInferenceRolloutStrategy) HasMaxSurge() bool`

HasMaxSurge returns a boolean if a field has been set.

### SetMaxSurgeNil

`func (o *DistributedInferenceRolloutStrategy) SetMaxSurgeNil(b bool)`

 SetMaxSurgeNil sets the value for MaxSurge to be an explicit nil

### UnsetMaxSurge
`func (o *DistributedInferenceRolloutStrategy) UnsetMaxSurge()`

UnsetMaxSurge ensures that no value is present for MaxSurge, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


