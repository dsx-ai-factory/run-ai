# LoadAwareRouting

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Enabled** | Pointer to **NullableBool** | Turns load-aware routing on. | [optional] [default to false]
**Profile** | Pointer to [**NullableLoadAwareRoutingProfile**](LoadAwareRoutingProfile.md) |  | [optional] 
**Weights** | Pointer to [**NullableLoadAwareRoutingWeights**](LoadAwareRoutingWeights.md) |  | [optional] 
**ModelServer** | Pointer to [**NullableLoadAwareRoutingModelServer**](LoadAwareRoutingModelServer.md) |  | [optional] 

## Methods

### NewLoadAwareRouting

`func NewLoadAwareRouting() *LoadAwareRouting`

NewLoadAwareRouting instantiates a new LoadAwareRouting object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewLoadAwareRoutingWithDefaults

`func NewLoadAwareRoutingWithDefaults() *LoadAwareRouting`

NewLoadAwareRoutingWithDefaults instantiates a new LoadAwareRouting object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetEnabled

`func (o *LoadAwareRouting) GetEnabled() bool`

GetEnabled returns the Enabled field if non-nil, zero value otherwise.

### GetEnabledOk

`func (o *LoadAwareRouting) GetEnabledOk() (*bool, bool)`

GetEnabledOk returns a tuple with the Enabled field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEnabled

`func (o *LoadAwareRouting) SetEnabled(v bool)`

SetEnabled sets Enabled field to given value.

### HasEnabled

`func (o *LoadAwareRouting) HasEnabled() bool`

HasEnabled returns a boolean if a field has been set.

### SetEnabledNil

`func (o *LoadAwareRouting) SetEnabledNil(b bool)`

 SetEnabledNil sets the value for Enabled to be an explicit nil

### UnsetEnabled
`func (o *LoadAwareRouting) UnsetEnabled()`

UnsetEnabled ensures that no value is present for Enabled, not even an explicit nil
### GetProfile

`func (o *LoadAwareRouting) GetProfile() LoadAwareRoutingProfile`

GetProfile returns the Profile field if non-nil, zero value otherwise.

### GetProfileOk

`func (o *LoadAwareRouting) GetProfileOk() (*LoadAwareRoutingProfile, bool)`

GetProfileOk returns a tuple with the Profile field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetProfile

`func (o *LoadAwareRouting) SetProfile(v LoadAwareRoutingProfile)`

SetProfile sets Profile field to given value.

### HasProfile

`func (o *LoadAwareRouting) HasProfile() bool`

HasProfile returns a boolean if a field has been set.

### SetProfileNil

`func (o *LoadAwareRouting) SetProfileNil(b bool)`

 SetProfileNil sets the value for Profile to be an explicit nil

### UnsetProfile
`func (o *LoadAwareRouting) UnsetProfile()`

UnsetProfile ensures that no value is present for Profile, not even an explicit nil
### GetWeights

`func (o *LoadAwareRouting) GetWeights() LoadAwareRoutingWeights`

GetWeights returns the Weights field if non-nil, zero value otherwise.

### GetWeightsOk

`func (o *LoadAwareRouting) GetWeightsOk() (*LoadAwareRoutingWeights, bool)`

GetWeightsOk returns a tuple with the Weights field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWeights

`func (o *LoadAwareRouting) SetWeights(v LoadAwareRoutingWeights)`

SetWeights sets Weights field to given value.

### HasWeights

`func (o *LoadAwareRouting) HasWeights() bool`

HasWeights returns a boolean if a field has been set.

### SetWeightsNil

`func (o *LoadAwareRouting) SetWeightsNil(b bool)`

 SetWeightsNil sets the value for Weights to be an explicit nil

### UnsetWeights
`func (o *LoadAwareRouting) UnsetWeights()`

UnsetWeights ensures that no value is present for Weights, not even an explicit nil
### GetModelServer

`func (o *LoadAwareRouting) GetModelServer() LoadAwareRoutingModelServer`

GetModelServer returns the ModelServer field if non-nil, zero value otherwise.

### GetModelServerOk

`func (o *LoadAwareRouting) GetModelServerOk() (*LoadAwareRoutingModelServer, bool)`

GetModelServerOk returns a tuple with the ModelServer field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModelServer

`func (o *LoadAwareRouting) SetModelServer(v LoadAwareRoutingModelServer)`

SetModelServer sets ModelServer field to given value.

### HasModelServer

`func (o *LoadAwareRouting) HasModelServer() bool`

HasModelServer returns a boolean if a field has been set.

### SetModelServerNil

`func (o *LoadAwareRouting) SetModelServerNil(b bool)`

 SetModelServerNil sets the value for ModelServer to be an explicit nil

### UnsetModelServer
`func (o *LoadAwareRouting) UnsetModelServer()`

UnsetModelServer ensures that no value is present for ModelServer, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


