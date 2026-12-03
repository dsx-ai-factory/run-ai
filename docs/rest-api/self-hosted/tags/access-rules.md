Access rules provide user authorization to system resources and entities.
An access rule assigns a role to a subject (a user, a group, or a service account) in a scope.
Access rules are managed using Role-based access control (RBAC), which is a policy-neutral
access control mechanism defined around roles and privileges.
The components of RBAC make it simple to manage access to system resources and entities.
For further information see, [Access rules](/run-ai/self-hosted/documentation/platform-management/authentication/access-rules) and [Access control](/run-ai/self-hosted/documentation/platform-management/authentication/overview).

Use the Access Rules endpoints to bind a role to a subject in a scope, and to list, retrieve, count, and delete access rules.

The endpoints are grouped as follows:

* **Batch Operations** - Create or delete multiple access rules in a single batch request.
* **Rules for Authenticated Users** - Create an access rule for all authenticated users and service accounts for a given role and scope.
