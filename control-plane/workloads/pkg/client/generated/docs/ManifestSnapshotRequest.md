# ManifestSnapshotRequest

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**ClusterId** | **string** |  | 
**ProjectId** | **string** |  | 
**DepartmentId** | **string** |  | 
**WorkloadType** | **string** | Kubernetes kind from the outgoing queue record. | 
**Name** | **string** |  | 
**CreatedAt** | **time.Time** |  | 
**CreatedBy** | **string** |  | 
**UpdatedAt** | **time.Time** |  | 
**UpdatedBy** | **string** |  | 
**RawManifest** | **string** | Outgoing raw manifest encoded as a JSON object, preserving Kubernetes integer values. | 
**EffectiveManifest** | **string** | Outgoing effective manifest encoded as a JSON object. | 
**Configuration** | Pointer to **string** | Outgoing plugin settings encoded as a JSON object, when present. | [optional] 

## Methods

### NewManifestSnapshotRequest

`func NewManifestSnapshotRequest(clusterId string, projectId string, departmentId string, workloadType string, name string, createdAt time.Time, createdBy string, updatedAt time.Time, updatedBy string, rawManifest string, effectiveManifest string, ) *ManifestSnapshotRequest`

NewManifestSnapshotRequest instantiates a new ManifestSnapshotRequest object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewManifestSnapshotRequestWithDefaults

`func NewManifestSnapshotRequestWithDefaults() *ManifestSnapshotRequest`

NewManifestSnapshotRequestWithDefaults instantiates a new ManifestSnapshotRequest object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetClusterId

`func (o *ManifestSnapshotRequest) GetClusterId() string`

GetClusterId returns the ClusterId field if non-nil, zero value otherwise.

### GetClusterIdOk

`func (o *ManifestSnapshotRequest) GetClusterIdOk() (*string, bool)`

GetClusterIdOk returns a tuple with the ClusterId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetClusterId

`func (o *ManifestSnapshotRequest) SetClusterId(v string)`

SetClusterId sets ClusterId field to given value.


### GetProjectId

`func (o *ManifestSnapshotRequest) GetProjectId() string`

GetProjectId returns the ProjectId field if non-nil, zero value otherwise.

### GetProjectIdOk

`func (o *ManifestSnapshotRequest) GetProjectIdOk() (*string, bool)`

GetProjectIdOk returns a tuple with the ProjectId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetProjectId

`func (o *ManifestSnapshotRequest) SetProjectId(v string)`

SetProjectId sets ProjectId field to given value.


### GetDepartmentId

`func (o *ManifestSnapshotRequest) GetDepartmentId() string`

GetDepartmentId returns the DepartmentId field if non-nil, zero value otherwise.

### GetDepartmentIdOk

`func (o *ManifestSnapshotRequest) GetDepartmentIdOk() (*string, bool)`

GetDepartmentIdOk returns a tuple with the DepartmentId field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetDepartmentId

`func (o *ManifestSnapshotRequest) SetDepartmentId(v string)`

SetDepartmentId sets DepartmentId field to given value.


### GetWorkloadType

`func (o *ManifestSnapshotRequest) GetWorkloadType() string`

GetWorkloadType returns the WorkloadType field if non-nil, zero value otherwise.

### GetWorkloadTypeOk

`func (o *ManifestSnapshotRequest) GetWorkloadTypeOk() (*string, bool)`

GetWorkloadTypeOk returns a tuple with the WorkloadType field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetWorkloadType

`func (o *ManifestSnapshotRequest) SetWorkloadType(v string)`

SetWorkloadType sets WorkloadType field to given value.


### GetName

`func (o *ManifestSnapshotRequest) GetName() string`

GetName returns the Name field if non-nil, zero value otherwise.

### GetNameOk

`func (o *ManifestSnapshotRequest) GetNameOk() (*string, bool)`

GetNameOk returns a tuple with the Name field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetName

`func (o *ManifestSnapshotRequest) SetName(v string)`

SetName sets Name field to given value.


### GetCreatedAt

`func (o *ManifestSnapshotRequest) GetCreatedAt() time.Time`

GetCreatedAt returns the CreatedAt field if non-nil, zero value otherwise.

### GetCreatedAtOk

`func (o *ManifestSnapshotRequest) GetCreatedAtOk() (*time.Time, bool)`

GetCreatedAtOk returns a tuple with the CreatedAt field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetCreatedAt

`func (o *ManifestSnapshotRequest) SetCreatedAt(v time.Time)`

SetCreatedAt sets CreatedAt field to given value.


### GetCreatedBy

`func (o *ManifestSnapshotRequest) GetCreatedBy() string`

GetCreatedBy returns the CreatedBy field if non-nil, zero value otherwise.

### GetCreatedByOk

`func (o *ManifestSnapshotRequest) GetCreatedByOk() (*string, bool)`

GetCreatedByOk returns a tuple with the CreatedBy field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetCreatedBy

`func (o *ManifestSnapshotRequest) SetCreatedBy(v string)`

SetCreatedBy sets CreatedBy field to given value.


### GetUpdatedAt

`func (o *ManifestSnapshotRequest) GetUpdatedAt() time.Time`

GetUpdatedAt returns the UpdatedAt field if non-nil, zero value otherwise.

### GetUpdatedAtOk

`func (o *ManifestSnapshotRequest) GetUpdatedAtOk() (*time.Time, bool)`

GetUpdatedAtOk returns a tuple with the UpdatedAt field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdatedAt

`func (o *ManifestSnapshotRequest) SetUpdatedAt(v time.Time)`

SetUpdatedAt sets UpdatedAt field to given value.


### GetUpdatedBy

`func (o *ManifestSnapshotRequest) GetUpdatedBy() string`

GetUpdatedBy returns the UpdatedBy field if non-nil, zero value otherwise.

### GetUpdatedByOk

`func (o *ManifestSnapshotRequest) GetUpdatedByOk() (*string, bool)`

GetUpdatedByOk returns a tuple with the UpdatedBy field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdatedBy

`func (o *ManifestSnapshotRequest) SetUpdatedBy(v string)`

SetUpdatedBy sets UpdatedBy field to given value.


### GetRawManifest

`func (o *ManifestSnapshotRequest) GetRawManifest() string`

GetRawManifest returns the RawManifest field if non-nil, zero value otherwise.

### GetRawManifestOk

`func (o *ManifestSnapshotRequest) GetRawManifestOk() (*string, bool)`

GetRawManifestOk returns a tuple with the RawManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRawManifest

`func (o *ManifestSnapshotRequest) SetRawManifest(v string)`

SetRawManifest sets RawManifest field to given value.


### GetEffectiveManifest

`func (o *ManifestSnapshotRequest) GetEffectiveManifest() string`

GetEffectiveManifest returns the EffectiveManifest field if non-nil, zero value otherwise.

### GetEffectiveManifestOk

`func (o *ManifestSnapshotRequest) GetEffectiveManifestOk() (*string, bool)`

GetEffectiveManifestOk returns a tuple with the EffectiveManifest field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetEffectiveManifest

`func (o *ManifestSnapshotRequest) SetEffectiveManifest(v string)`

SetEffectiveManifest sets EffectiveManifest field to given value.


### GetConfiguration

`func (o *ManifestSnapshotRequest) GetConfiguration() string`

GetConfiguration returns the Configuration field if non-nil, zero value otherwise.

### GetConfigurationOk

`func (o *ManifestSnapshotRequest) GetConfigurationOk() (*string, bool)`

GetConfigurationOk returns a tuple with the Configuration field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetConfiguration

`func (o *ManifestSnapshotRequest) SetConfiguration(v string)`

SetConfiguration sets Configuration field to given value.

### HasConfiguration

`func (o *ManifestSnapshotRequest) HasConfiguration() bool`

HasConfiguration returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


