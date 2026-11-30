# RequestRoutingWeights

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Queue** | Pointer to **NullableInt32** | Prefer replicas with fewer queued requests. | [optional] 
**KvCache** | Pointer to **NullableInt32** | Prefer replicas with more free KV cache. | [optional] 
**PrefixCache** | Pointer to **NullableInt32** | Prefer replicas that already hold the beginning of the prompt. | [optional] 

## Methods

### NewRequestRoutingWeights

`func NewRequestRoutingWeights() *RequestRoutingWeights`

NewRequestRoutingWeights instantiates a new RequestRoutingWeights object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewRequestRoutingWeightsWithDefaults

`func NewRequestRoutingWeightsWithDefaults() *RequestRoutingWeights`

NewRequestRoutingWeightsWithDefaults instantiates a new RequestRoutingWeights object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetQueue

`func (o *RequestRoutingWeights) GetQueue() int32`

GetQueue returns the Queue field if non-nil, zero value otherwise.

### GetQueueOk

`func (o *RequestRoutingWeights) GetQueueOk() (*int32, bool)`

GetQueueOk returns a tuple with the Queue field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetQueue

`func (o *RequestRoutingWeights) SetQueue(v int32)`

SetQueue sets Queue field to given value.

### HasQueue

`func (o *RequestRoutingWeights) HasQueue() bool`

HasQueue returns a boolean if a field has been set.

### SetQueueNil

`func (o *RequestRoutingWeights) SetQueueNil(b bool)`

 SetQueueNil sets the value for Queue to be an explicit nil

### UnsetQueue
`func (o *RequestRoutingWeights) UnsetQueue()`

UnsetQueue ensures that no value is present for Queue, not even an explicit nil
### GetKvCache

`func (o *RequestRoutingWeights) GetKvCache() int32`

GetKvCache returns the KvCache field if non-nil, zero value otherwise.

### GetKvCacheOk

`func (o *RequestRoutingWeights) GetKvCacheOk() (*int32, bool)`

GetKvCacheOk returns a tuple with the KvCache field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetKvCache

`func (o *RequestRoutingWeights) SetKvCache(v int32)`

SetKvCache sets KvCache field to given value.

### HasKvCache

`func (o *RequestRoutingWeights) HasKvCache() bool`

HasKvCache returns a boolean if a field has been set.

### SetKvCacheNil

`func (o *RequestRoutingWeights) SetKvCacheNil(b bool)`

 SetKvCacheNil sets the value for KvCache to be an explicit nil

### UnsetKvCache
`func (o *RequestRoutingWeights) UnsetKvCache()`

UnsetKvCache ensures that no value is present for KvCache, not even an explicit nil
### GetPrefixCache

`func (o *RequestRoutingWeights) GetPrefixCache() int32`

GetPrefixCache returns the PrefixCache field if non-nil, zero value otherwise.

### GetPrefixCacheOk

`func (o *RequestRoutingWeights) GetPrefixCacheOk() (*int32, bool)`

GetPrefixCacheOk returns a tuple with the PrefixCache field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPrefixCache

`func (o *RequestRoutingWeights) SetPrefixCache(v int32)`

SetPrefixCache sets PrefixCache field to given value.

### HasPrefixCache

`func (o *RequestRoutingWeights) HasPrefixCache() bool`

HasPrefixCache returns a boolean if a field has been set.

### SetPrefixCacheNil

`func (o *RequestRoutingWeights) SetPrefixCacheNil(b bool)`

 SetPrefixCacheNil sets the value for PrefixCache to be an explicit nil

### UnsetPrefixCache
`func (o *RequestRoutingWeights) UnsetPrefixCache()`

UnsetPrefixCache ensures that no value is present for PrefixCache, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


