# LoadAwareRoutingWeights

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Queue** | Pointer to **NullableInt32** | Prefer replicas with fewer queued requests. | [optional] 
**KvCache** | Pointer to **NullableInt32** | Prefer replicas with more free KV cache. | [optional] 
**PrefixCache** | Pointer to **NullableInt32** | Prefer replicas that already hold the beginning of the prompt. | [optional] 

## Methods

### NewLoadAwareRoutingWeights

`func NewLoadAwareRoutingWeights() *LoadAwareRoutingWeights`

NewLoadAwareRoutingWeights instantiates a new LoadAwareRoutingWeights object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewLoadAwareRoutingWeightsWithDefaults

`func NewLoadAwareRoutingWeightsWithDefaults() *LoadAwareRoutingWeights`

NewLoadAwareRoutingWeightsWithDefaults instantiates a new LoadAwareRoutingWeights object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetQueue

`func (o *LoadAwareRoutingWeights) GetQueue() int32`

GetQueue returns the Queue field if non-nil, zero value otherwise.

### GetQueueOk

`func (o *LoadAwareRoutingWeights) GetQueueOk() (*int32, bool)`

GetQueueOk returns a tuple with the Queue field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetQueue

`func (o *LoadAwareRoutingWeights) SetQueue(v int32)`

SetQueue sets Queue field to given value.

### HasQueue

`func (o *LoadAwareRoutingWeights) HasQueue() bool`

HasQueue returns a boolean if a field has been set.

### SetQueueNil

`func (o *LoadAwareRoutingWeights) SetQueueNil(b bool)`

 SetQueueNil sets the value for Queue to be an explicit nil

### UnsetQueue
`func (o *LoadAwareRoutingWeights) UnsetQueue()`

UnsetQueue ensures that no value is present for Queue, not even an explicit nil
### GetKvCache

`func (o *LoadAwareRoutingWeights) GetKvCache() int32`

GetKvCache returns the KvCache field if non-nil, zero value otherwise.

### GetKvCacheOk

`func (o *LoadAwareRoutingWeights) GetKvCacheOk() (*int32, bool)`

GetKvCacheOk returns a tuple with the KvCache field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetKvCache

`func (o *LoadAwareRoutingWeights) SetKvCache(v int32)`

SetKvCache sets KvCache field to given value.

### HasKvCache

`func (o *LoadAwareRoutingWeights) HasKvCache() bool`

HasKvCache returns a boolean if a field has been set.

### SetKvCacheNil

`func (o *LoadAwareRoutingWeights) SetKvCacheNil(b bool)`

 SetKvCacheNil sets the value for KvCache to be an explicit nil

### UnsetKvCache
`func (o *LoadAwareRoutingWeights) UnsetKvCache()`

UnsetKvCache ensures that no value is present for KvCache, not even an explicit nil
### GetPrefixCache

`func (o *LoadAwareRoutingWeights) GetPrefixCache() int32`

GetPrefixCache returns the PrefixCache field if non-nil, zero value otherwise.

### GetPrefixCacheOk

`func (o *LoadAwareRoutingWeights) GetPrefixCacheOk() (*int32, bool)`

GetPrefixCacheOk returns a tuple with the PrefixCache field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPrefixCache

`func (o *LoadAwareRoutingWeights) SetPrefixCache(v int32)`

SetPrefixCache sets PrefixCache field to given value.

### HasPrefixCache

`func (o *LoadAwareRoutingWeights) HasPrefixCache() bool`

HasPrefixCache returns a boolean if a field has been set.

### SetPrefixCacheNil

`func (o *LoadAwareRoutingWeights) SetPrefixCacheNil(b bool)`

 SetPrefixCacheNil sets the value for PrefixCache to be an explicit nil

### UnsetPrefixCache
`func (o *LoadAwareRoutingWeights) UnsetPrefixCache()`

UnsetPrefixCache ensures that no value is present for PrefixCache, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


