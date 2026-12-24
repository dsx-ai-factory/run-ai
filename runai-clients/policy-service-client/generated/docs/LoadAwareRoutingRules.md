# LoadAwareRoutingRules

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Enabled** | Pointer to [**NullableBooleanRules**](BooleanRules.md) |  | [optional] 
**Profile** | Pointer to [**NullableLoadAwareRoutingProfileRules**](LoadAwareRoutingProfileRules.md) |  | [optional] 
**ModelServer** | Pointer to [**NullableLoadAwareRoutingModelServerRules**](LoadAwareRoutingModelServerRules.md) |  | [optional] 

## Methods

### NewLoadAwareRoutingRules

`func NewLoadAwareRoutingRules() *LoadAwareRoutingRules`

NewLoadAwareRoutingRules instantiates a new LoadAwareRoutingRules object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewLoadAwareRoutingRulesWithDefaults

`func NewLoadAwareRoutingRulesWithDefaults() *LoadAwareRoutingRules`

NewLoadAwareRoutingRulesWithDefaults instantiates a new LoadAwareRoutingRules object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetEnabled

`func (o *LoadAwareRoutingRules) GetEnabled() BooleanRules`

GetEnabled returns the Enabled field if non-nil, zero value otherwise.

### GetEnabledOk

`func (o *LoadAwareRoutingRules) GetEnabledOk() (*BooleanRules, bool)`

GetEnabledOk returns a tuple with the Enabled field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEnabled

`func (o *LoadAwareRoutingRules) SetEnabled(v BooleanRules)`

SetEnabled sets Enabled field to given value.

### HasEnabled

`func (o *LoadAwareRoutingRules) HasEnabled() bool`

HasEnabled returns a boolean if a field has been set.

### SetEnabledNil

`func (o *LoadAwareRoutingRules) SetEnabledNil(b bool)`

 SetEnabledNil sets the value for Enabled to be an explicit nil

### UnsetEnabled
`func (o *LoadAwareRoutingRules) UnsetEnabled()`

UnsetEnabled ensures that no value is present for Enabled, not even an explicit nil
### GetProfile

`func (o *LoadAwareRoutingRules) GetProfile() LoadAwareRoutingProfileRules`

GetProfile returns the Profile field if non-nil, zero value otherwise.

### GetProfileOk

`func (o *LoadAwareRoutingRules) GetProfileOk() (*LoadAwareRoutingProfileRules, bool)`

GetProfileOk returns a tuple with the Profile field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetProfile

`func (o *LoadAwareRoutingRules) SetProfile(v LoadAwareRoutingProfileRules)`

SetProfile sets Profile field to given value.

### HasProfile

`func (o *LoadAwareRoutingRules) HasProfile() bool`

HasProfile returns a boolean if a field has been set.

### SetProfileNil

`func (o *LoadAwareRoutingRules) SetProfileNil(b bool)`

 SetProfileNil sets the value for Profile to be an explicit nil

### UnsetProfile
`func (o *LoadAwareRoutingRules) UnsetProfile()`

UnsetProfile ensures that no value is present for Profile, not even an explicit nil
### GetModelServer

`func (o *LoadAwareRoutingRules) GetModelServer() LoadAwareRoutingModelServerRules`

GetModelServer returns the ModelServer field if non-nil, zero value otherwise.

### GetModelServerOk

`func (o *LoadAwareRoutingRules) GetModelServerOk() (*LoadAwareRoutingModelServerRules, bool)`

GetModelServerOk returns a tuple with the ModelServer field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModelServer

`func (o *LoadAwareRoutingRules) SetModelServer(v LoadAwareRoutingModelServerRules)`

SetModelServer sets ModelServer field to given value.

### HasModelServer

`func (o *LoadAwareRoutingRules) HasModelServer() bool`

HasModelServer returns a boolean if a field has been set.

### SetModelServerNil

`func (o *LoadAwareRoutingRules) SetModelServerNil(b bool)`

 SetModelServerNil sets the value for ModelServer to be an explicit nil

### UnsetModelServer
`func (o *LoadAwareRoutingRules) UnsetModelServer()`

UnsetModelServer ensures that no value is present for ModelServer, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


