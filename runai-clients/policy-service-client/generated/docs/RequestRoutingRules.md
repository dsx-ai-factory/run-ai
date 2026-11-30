# RequestRoutingRules

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Enabled** | Pointer to [**NullableBooleanRules**](BooleanRules.md) |  | [optional] 
**Profile** | Pointer to [**NullableRequestRoutingProfileRules**](RequestRoutingProfileRules.md) |  | [optional] 
**ModelServer** | Pointer to [**NullableRequestRoutingModelServerRules**](RequestRoutingModelServerRules.md) |  | [optional] 

## Methods

### NewRequestRoutingRules

`func NewRequestRoutingRules() *RequestRoutingRules`

NewRequestRoutingRules instantiates a new RequestRoutingRules object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewRequestRoutingRulesWithDefaults

`func NewRequestRoutingRulesWithDefaults() *RequestRoutingRules`

NewRequestRoutingRulesWithDefaults instantiates a new RequestRoutingRules object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetEnabled

`func (o *RequestRoutingRules) GetEnabled() BooleanRules`

GetEnabled returns the Enabled field if non-nil, zero value otherwise.

### GetEnabledOk

`func (o *RequestRoutingRules) GetEnabledOk() (*BooleanRules, bool)`

GetEnabledOk returns a tuple with the Enabled field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEnabled

`func (o *RequestRoutingRules) SetEnabled(v BooleanRules)`

SetEnabled sets Enabled field to given value.

### HasEnabled

`func (o *RequestRoutingRules) HasEnabled() bool`

HasEnabled returns a boolean if a field has been set.

### SetEnabledNil

`func (o *RequestRoutingRules) SetEnabledNil(b bool)`

 SetEnabledNil sets the value for Enabled to be an explicit nil

### UnsetEnabled
`func (o *RequestRoutingRules) UnsetEnabled()`

UnsetEnabled ensures that no value is present for Enabled, not even an explicit nil
### GetProfile

`func (o *RequestRoutingRules) GetProfile() RequestRoutingProfileRules`

GetProfile returns the Profile field if non-nil, zero value otherwise.

### GetProfileOk

`func (o *RequestRoutingRules) GetProfileOk() (*RequestRoutingProfileRules, bool)`

GetProfileOk returns a tuple with the Profile field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetProfile

`func (o *RequestRoutingRules) SetProfile(v RequestRoutingProfileRules)`

SetProfile sets Profile field to given value.

### HasProfile

`func (o *RequestRoutingRules) HasProfile() bool`

HasProfile returns a boolean if a field has been set.

### SetProfileNil

`func (o *RequestRoutingRules) SetProfileNil(b bool)`

 SetProfileNil sets the value for Profile to be an explicit nil

### UnsetProfile
`func (o *RequestRoutingRules) UnsetProfile()`

UnsetProfile ensures that no value is present for Profile, not even an explicit nil
### GetModelServer

`func (o *RequestRoutingRules) GetModelServer() RequestRoutingModelServerRules`

GetModelServer returns the ModelServer field if non-nil, zero value otherwise.

### GetModelServerOk

`func (o *RequestRoutingRules) GetModelServerOk() (*RequestRoutingModelServerRules, bool)`

GetModelServerOk returns a tuple with the ModelServer field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetModelServer

`func (o *RequestRoutingRules) SetModelServer(v RequestRoutingModelServerRules)`

SetModelServer sets ModelServer field to given value.

### HasModelServer

`func (o *RequestRoutingRules) HasModelServer() bool`

HasModelServer returns a boolean if a field has been set.

### SetModelServerNil

`func (o *RequestRoutingRules) SetModelServerNil(b bool)`

 SetModelServerNil sets the value for ModelServer to be an explicit nil

### UnsetModelServer
`func (o *RequestRoutingRules) UnsetModelServer()`

UnsetModelServer ensures that no value is present for ModelServer, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


