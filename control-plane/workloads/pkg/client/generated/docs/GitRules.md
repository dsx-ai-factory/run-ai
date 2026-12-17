# GitRules

## Properties

Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**Repository** | Pointer to [**NullableStringRules**](StringRules.md) |  | [optional] 
**Branch** | Pointer to [**NullableStringRules**](StringRules.md) |  | [optional] 
**Revision** | Pointer to [**NullableStringRules**](StringRules.md) |  | [optional] 
**Path** | Pointer to [**NullableStringRules**](StringRules.md) |  | [optional] 
**SizeLimit** | Pointer to [**NullableQuantityRules**](QuantityRules.md) |  | [optional] 

## Methods

### NewGitRules

`func NewGitRules() *GitRules`

NewGitRules instantiates a new GitRules object
This constructor will assign default values to properties that have it defined,
and makes sure properties required by API are set, but the set of arguments
will change when the set of required properties is changed

### NewGitRulesWithDefaults

`func NewGitRulesWithDefaults() *GitRules`

NewGitRulesWithDefaults instantiates a new GitRules object
This constructor will only assign default values to properties that have it defined,
but it doesn't guarantee that properties required by API are set

### GetRepository

`func (o *GitRules) GetRepository() StringRules`

GetRepository returns the Repository field if non-nil, zero value otherwise.

### GetRepositoryOk

`func (o *GitRules) GetRepositoryOk() (*StringRules, bool)`

GetRepositoryOk returns a tuple with the Repository field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRepository

`func (o *GitRules) SetRepository(v StringRules)`

SetRepository sets Repository field to given value.

### HasRepository

`func (o *GitRules) HasRepository() bool`

HasRepository returns a boolean if a field has been set.

### SetRepositoryNil

`func (o *GitRules) SetRepositoryNil(b bool)`

 SetRepositoryNil sets the value for Repository to be an explicit nil

### UnsetRepository
`func (o *GitRules) UnsetRepository()`

UnsetRepository ensures that no value is present for Repository, not even an explicit nil
### GetBranch

`func (o *GitRules) GetBranch() StringRules`

GetBranch returns the Branch field if non-nil, zero value otherwise.

### GetBranchOk

`func (o *GitRules) GetBranchOk() (*StringRules, bool)`

GetBranchOk returns a tuple with the Branch field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetBranch

`func (o *GitRules) SetBranch(v StringRules)`

SetBranch sets Branch field to given value.

### HasBranch

`func (o *GitRules) HasBranch() bool`

HasBranch returns a boolean if a field has been set.

### SetBranchNil

`func (o *GitRules) SetBranchNil(b bool)`

 SetBranchNil sets the value for Branch to be an explicit nil

### UnsetBranch
`func (o *GitRules) UnsetBranch()`

UnsetBranch ensures that no value is present for Branch, not even an explicit nil
### GetRevision

`func (o *GitRules) GetRevision() StringRules`

GetRevision returns the Revision field if non-nil, zero value otherwise.

### GetRevisionOk

`func (o *GitRules) GetRevisionOk() (*StringRules, bool)`

GetRevisionOk returns a tuple with the Revision field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetRevision

`func (o *GitRules) SetRevision(v StringRules)`

SetRevision sets Revision field to given value.

### HasRevision

`func (o *GitRules) HasRevision() bool`

HasRevision returns a boolean if a field has been set.

### SetRevisionNil

`func (o *GitRules) SetRevisionNil(b bool)`

 SetRevisionNil sets the value for Revision to be an explicit nil

### UnsetRevision
`func (o *GitRules) UnsetRevision()`

UnsetRevision ensures that no value is present for Revision, not even an explicit nil
### GetPath

`func (o *GitRules) GetPath() StringRules`

GetPath returns the Path field if non-nil, zero value otherwise.

### GetPathOk

`func (o *GitRules) GetPathOk() (*StringRules, bool)`

GetPathOk returns a tuple with the Path field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetPath

`func (o *GitRules) SetPath(v StringRules)`

SetPath sets Path field to given value.

### HasPath

`func (o *GitRules) HasPath() bool`

HasPath returns a boolean if a field has been set.

### SetPathNil

`func (o *GitRules) SetPathNil(b bool)`

 SetPathNil sets the value for Path to be an explicit nil

### UnsetPath
`func (o *GitRules) UnsetPath()`

UnsetPath ensures that no value is present for Path, not even an explicit nil
### GetSizeLimit

`func (o *GitRules) GetSizeLimit() QuantityRules`

GetSizeLimit returns the SizeLimit field if non-nil, zero value otherwise.

### GetSizeLimitOk

`func (o *GitRules) GetSizeLimitOk() (*QuantityRules, bool)`

GetSizeLimitOk returns a tuple with the SizeLimit field if it's non-nil, zero value otherwise
and a boolean to check if the value has been set.

### SetSizeLimit

`func (o *GitRules) SetSizeLimit(v QuantityRules)`

SetSizeLimit sets SizeLimit field to given value.

### HasSizeLimit

`func (o *GitRules) HasSizeLimit() bool`

HasSizeLimit returns a boolean if a field has been set.

### SetSizeLimitNil

`func (o *GitRules) SetSizeLimitNil(b bool)`

 SetSizeLimitNil sets the value for SizeLimit to be an explicit nil

### UnsetSizeLimit
`func (o *GitRules) UnsetSizeLimit()`

UnsetSizeLimit ensures that no value is present for SizeLimit, not even an explicit nil

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


