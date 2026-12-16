# ScaleWindowField

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**ScaleWindowSeconds** | Pointer to **NullableInt32** | The time window (in seconds) the autoscaler uses before it scales. Must be between 6 and 3600. When omitted, the autoscaler defaults of the cluster apply. With the throughput and concurrency metrics (Knative KPA), this is the window over which the metric is averaged. With the latency and custom metrics (Kubernetes HPA), this sets the HPA scale-up and scale-down stabilization window. | [optional] 

## Methods

### NewScaleWindowField

`func NewScaleWindowField() *ScaleWindowField`

NewScaleWindowField instantiates a new ScaleWindowField object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewScaleWindowFieldWithDefaults

`func NewScaleWindowFieldWithDefaults() *ScaleWindowField`

NewScaleWindowFieldWithDefaults instantiates a new ScaleWindowField object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetScaleWindowSeconds

`func (o *ScaleWindowField) GetScaleWindowSeconds() int32`

GetScaleWindowSeconds returns the ScaleWindowSeconds field if non-nil, zero value otherwise.

### GetScaleWindowSecondsOk

`func (o *ScaleWindowField) GetScaleWindowSecondsOk() (*int32, bool)`

GetScaleWindowSecondsOk returns a tuple with the ScaleWindowSeconds field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetScaleWindowSeconds

`func (o *ScaleWindowField) SetScaleWindowSeconds(v int32)`

SetScaleWindowSeconds sets ScaleWindowSeconds field to given value.

### HasScaleWindowSeconds

`func (o *ScaleWindowField) HasScaleWindowSeconds() bool`

HasScaleWindowSeconds returns a boolean if a field has been set.

### SetScaleWindowSecondsNil

`func (o *ScaleWindowField) SetScaleWindowSecondsNil(b bool)`

 SetScaleWindowSecondsNil sets the value for ScaleWindowSeconds to be an explicit nil

### UnsetScaleWindowSeconds
`func (o *ScaleWindowField) UnsetScaleWindowSeconds()`

UnsetScaleWindowSeconds ensures that no value is present for ScaleWindowSeconds, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


