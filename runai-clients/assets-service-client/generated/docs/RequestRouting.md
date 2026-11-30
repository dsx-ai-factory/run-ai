# RequestRouting

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Enabled** | Pointer to **NullableBool** | Turns load-aware routing on. | [optional] [default to false]
**Profile** | Pointer to [**NullableRequestRoutingProfile**](RequestRoutingProfile.md) |  | [optional] 
**Weights** | Pointer to [**NullableRequestRoutingWeights**](RequestRoutingWeights.md) |  | [optional] 
**ModelServer** | Pointer to [**NullableRequestRoutingModelServer**](RequestRoutingModelServer.md) |  | [optional] 

## Methods

### NewRequestRouting

`func NewRequestRouting() *RequestRouting`

NewRequestRouting instantiates a new RequestRouting object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewRequestRoutingWithDefaults

`func NewRequestRoutingWithDefaults() *RequestRouting`

NewRequestRoutingWithDefaults instantiates a new RequestRouting object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetEnabled

`func (o *RequestRouting) GetEnabled() bool`

GetEnabled returns the Enabled field if non-nil, zero value otherwise.

### GetEnabledOk

`func (o *RequestRouting) GetEnabledOk() (*bool, bool)`

GetEnabledOk returns a tuple with the Enabled field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEnabled

`func (o *RequestRouting) SetEnabled(v bool)`

SetEnabled sets Enabled field to given value.

### HasEnabled

`func (o *RequestRouting) HasEnabled() bool`

HasEnabled returns a boolean if a field has been set.

### SetEnabledNil

`func (o *RequestRouting) SetEnabledNil(b bool)`

 SetEnabledNil sets the value for Enabled to be an explicit nil

### UnsetEnabled
`func (o *RequestRouting) UnsetEnabled()`

UnsetEnabled ensures that no value is present for Enabled, not even an explicit nil
### GetProfile

`func (o *RequestRouting) GetProfile() RequestRoutingProfile`

GetProfile returns the Profile field if non-nil, zero value otherwise.

### GetProfileOk

`func (o *RequestRouting) GetProfileOk() (*RequestRoutingProfile, bool)`

GetProfileOk returns a tuple with the Profile field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetProfile

`func (o *RequestRouting) SetProfile(v RequestRoutingProfile)`

SetProfile sets Profile field to given value.

### HasProfile

`func (o *RequestRouting) HasProfile() bool`

HasProfile returns a boolean if a field has been set.

### SetProfileNil

`func (o *RequestRouting) SetProfileNil(b bool)`

 SetProfileNil sets the value for Profile to be an explicit nil

### UnsetProfile
`func (o *RequestRouting) UnsetProfile()`

UnsetProfile ensures that no value is present for Profile, not even an explicit nil
### GetWeights

`func (o *RequestRouting) GetWeights() RequestRoutingWeights`

GetWeights returns the Weights field if non-nil, zero value otherwise.

### GetWeightsOk

`func (o *RequestRouting) GetWeightsOk() (*RequestRoutingWeights, bool)`

GetWeightsOk returns a tuple with the Weights field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWeights

`func (o *RequestRouting) SetWeights(v RequestRoutingWeights)`

SetWeights sets Weights field to given value.

### HasWeights

`func (o *RequestRouting) HasWeights() bool`

HasWeights returns a boolean if a field has been set.

### SetWeightsNil

`func (o *RequestRouting) SetWeightsNil(b bool)`

 SetWeightsNil sets the value for Weights to be an explicit nil

### UnsetWeights
`func (o *RequestRouting) UnsetWeights()`

UnsetWeights ensures that no value is present for Weights, not even an explicit nil
### GetModelServer

`func (o *RequestRouting) GetModelServer() RequestRoutingModelServer`

GetModelServer returns the ModelServer field if non-nil, zero value otherwise.

### GetModelServerOk

`func (o *RequestRouting) GetModelServerOk() (*RequestRoutingModelServer, bool)`

GetModelServerOk returns a tuple with the ModelServer field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModelServer

`func (o *RequestRouting) SetModelServer(v RequestRoutingModelServer)`

SetModelServer sets ModelServer field to given value.

### HasModelServer

`func (o *RequestRouting) HasModelServer() bool`

HasModelServer returns a boolean if a field has been set.

### SetModelServerNil

`func (o *RequestRouting) SetModelServerNil(b bool)`

 SetModelServerNil sets the value for ModelServer to be an explicit nil

### UnsetModelServer
`func (o *RequestRouting) UnsetModelServer()`

UnsetModelServer ensures that no value is present for ModelServer, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


