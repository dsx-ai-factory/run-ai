# ManifestSnapshotResponse

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**RawManifest** | **string** | Saved raw manifest encoded as a JSON object. | 
**EffectiveManifest** | **string** | Saved effective manifest encoded as a JSON object. | 
**Configuration** | Pointer to **string** | Saved plugin settings encoded as a JSON object, when present. | [optional] 

## Methods

### NewManifestSnapshotResponse

`func NewManifestSnapshotResponse(rawManifest string, effectiveManifest string, ) *ManifestSnapshotResponse`

NewManifestSnapshotResponse instantiates a new ManifestSnapshotResponse object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewManifestSnapshotResponseWithDefaults

`func NewManifestSnapshotResponseWithDefaults() *ManifestSnapshotResponse`

NewManifestSnapshotResponseWithDefaults instantiates a new ManifestSnapshotResponse object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetRawManifest

`func (o *ManifestSnapshotResponse) GetRawManifest() string`

GetRawManifest returns the RawManifest field if non-nil, zero value otherwise.

### GetRawManifestOk

`func (o *ManifestSnapshotResponse) GetRawManifestOk() (*string, bool)`

GetRawManifestOk returns a tuple with the RawManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRawManifest

`func (o *ManifestSnapshotResponse) SetRawManifest(v string)`

SetRawManifest sets RawManifest field to given value.


### GetEffectiveManifest

`func (o *ManifestSnapshotResponse) GetEffectiveManifest() string`

GetEffectiveManifest returns the EffectiveManifest field if non-nil, zero value otherwise.

### GetEffectiveManifestOk

`func (o *ManifestSnapshotResponse) GetEffectiveManifestOk() (*string, bool)`

GetEffectiveManifestOk returns a tuple with the EffectiveManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEffectiveManifest

`func (o *ManifestSnapshotResponse) SetEffectiveManifest(v string)`

SetEffectiveManifest sets EffectiveManifest field to given value.


### GetConfiguration

`func (o *ManifestSnapshotResponse) GetConfiguration() string`

GetConfiguration returns the Configuration field if non-nil, zero value otherwise.

### GetConfigurationOk

`func (o *ManifestSnapshotResponse) GetConfigurationOk() (*string, bool)`

GetConfigurationOk returns a tuple with the Configuration field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetConfiguration

`func (o *ManifestSnapshotResponse) SetConfiguration(v string)`

SetConfiguration sets Configuration field to given value.

### HasConfiguration

`func (o *ManifestSnapshotResponse) HasConfiguration() bool`

HasConfiguration returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


