# ClusterSyncReport

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Updates** | Pointer to [**[]ClusterSyncReportUpdate**](ClusterSyncReportUpdate.md) |  | [optional] 
**SyncFailedWorkloads** | Pointer to **bool** | Whether the agent requests a retry of failed workload syncs. | [optional] [default to false]

## Methods

### NewClusterSyncReport

`func NewClusterSyncReport() *ClusterSyncReport`

NewClusterSyncReport instantiates a new ClusterSyncReport object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewClusterSyncReportWithDefaults

`func NewClusterSyncReportWithDefaults() *ClusterSyncReport`

NewClusterSyncReportWithDefaults instantiates a new ClusterSyncReport object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetUpdates

`func (o *ClusterSyncReport) GetUpdates() []ClusterSyncReportUpdate`

GetUpdates returns the Updates field if non-nil, zero value otherwise.

### GetUpdatesOk

`func (o *ClusterSyncReport) GetUpdatesOk() (*[]ClusterSyncReportUpdate, bool)`

GetUpdatesOk returns a tuple with the Updates field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetUpdates

`func (o *ClusterSyncReport) SetUpdates(v []ClusterSyncReportUpdate)`

SetUpdates sets Updates field to given value.

### HasUpdates

`func (o *ClusterSyncReport) HasUpdates() bool`

HasUpdates returns a boolean if a field has been set.

### GetSyncFailedWorkloads

`func (o *ClusterSyncReport) GetSyncFailedWorkloads() bool`

GetSyncFailedWorkloads returns the SyncFailedWorkloads field if non-nil, zero value otherwise.

### GetSyncFailedWorkloadsOk

`func (o *ClusterSyncReport) GetSyncFailedWorkloadsOk() (*bool, bool)`

GetSyncFailedWorkloadsOk returns a tuple with the SyncFailedWorkloads field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSyncFailedWorkloads

`func (o *ClusterSyncReport) SetSyncFailedWorkloads(v bool)`

SetSyncFailedWorkloads sets SyncFailedWorkloads field to given value.

### HasSyncFailedWorkloads

`func (o *ClusterSyncReport) HasSyncFailedWorkloads() bool`

HasSyncFailedWorkloads returns a boolean if a field has been set.


[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


