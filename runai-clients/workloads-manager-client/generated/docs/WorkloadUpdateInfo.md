# WorkloadUpdateInfo

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**UpdateStatus** | [**WorkloadUpdateStatus**](WorkloadUpdateStatus.md) |  |
**AcceptedManifest** | [**NullableWorkloadConfigurationSnapshot**](WorkloadConfigurationSnapshot.md) |  |

## Methods

### NewWorkloadUpdateInfo

`func NewWorkloadUpdateInfo(updateStatus WorkloadUpdateStatus, acceptedManifest NullableWorkloadConfigurationSnapshot, ) *WorkloadUpdateInfo`

NewWorkloadUpdateInfo instantiates a new WorkloadUpdateInfo object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewWorkloadUpdateInfoWithDefaults

`func NewWorkloadUpdateInfoWithDefaults() *WorkloadUpdateInfo`

NewWorkloadUpdateInfoWithDefaults instantiates a new WorkloadUpdateInfo object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetUpdateStatus

`func (o *WorkloadUpdateInfo) GetUpdateStatus() WorkloadUpdateStatus`

GetUpdateStatus returns the UpdateStatus field if non-nil, zero value otherwise.

### GetUpdateStatusOk

`func (o *WorkloadUpdateInfo) GetUpdateStatusOk() (*WorkloadUpdateStatus, bool)`

GetUpdateStatusOk returns a tuple with the UpdateStatus field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdateStatus

`func (o *WorkloadUpdateInfo) SetUpdateStatus(v WorkloadUpdateStatus)`

SetUpdateStatus sets UpdateStatus field to given value.


### GetAcceptedManifest

`func (o *WorkloadUpdateInfo) GetAcceptedManifest() WorkloadConfigurationSnapshot`

GetAcceptedManifest returns the AcceptedManifest field if non-nil, zero value otherwise.

### GetAcceptedManifestOk

`func (o *WorkloadUpdateInfo) GetAcceptedManifestOk() (*WorkloadConfigurationSnapshot, bool)`

GetAcceptedManifestOk returns a tuple with the AcceptedManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetAcceptedManifest

`func (o *WorkloadUpdateInfo) SetAcceptedManifest(v WorkloadConfigurationSnapshot)`

SetAcceptedManifest sets AcceptedManifest field to given value.


### SetAcceptedManifestNil

`func (o *WorkloadUpdateInfo) SetAcceptedManifestNil(b bool)`

 SetAcceptedManifestNil sets the value for AcceptedManifest to be an explicit nil

### UnsetAcceptedManifest
`func (o *WorkloadUpdateInfo) UnsetAcceptedManifest()`

UnsetAcceptedManifest ensures that no value is present for AcceptedManifest, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)
