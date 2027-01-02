# Exposing a Workload Endpoint with Authorization

This tutorial shows how to expose a workload endpoint outside the cluster and control who can call it. You configure networking through the [Workloads v2](api:main-api:POST/api/v2/workloads) API, either when you submit the workload or later by updating it. NVIDIA Run:ai creates the Service, publishes it through the route object you supply, and, when you add authorization, places an authentication proxy in front of it.

In this tutorial, you will learn how to:

* Submit a workload with an external endpoint through the Workloads v2 API
* Publish the endpoint with a Gateway API HTTPRoute, a Kubernetes Ingress, or an OpenShift Route
* Restrict the endpoint to any signed-in user, to listed users, or to members of listed groups
* Protect a Service that your workload creates on its own
* Call the protected endpoint from a browser and from a script

## Prerequisites

Before you start, make sure the following requirements are met:

* Your administrator has:
  * Created a [project](../../platform-management/aiinitiatives/organization/projects.md) for you.
  * Configured the cluster to publish endpoints with one of the following: a Gateway API Gateway, an Ingress controller, or OpenShift Routes. For Gateway API, get the Gateway name and namespace from your administrator.
* You have:
  * A host name that resolves to the cluster Gateway, Ingress controller, or OpenShift router. For Gateway API, the TLS certificate of the Gateway must cover this host name.

## Step 1: Creating a User Access Key

Access keys are used for API integrations with NVIDIA Run:ai. An access key contains a client ID and a client secret. With the client credentials, you can obtain a token and use it within subsequent API calls.

In the NVIDIA Run:ai user interface:

1. Click the user avatar at the top right corner, then select **Settings**
2. Click **+ACCESS KEY**
3. Enter the access key's **name** and click **CREATE**
4. Copy the **Client ID** and **Client secret** and store securely
5. Click **DONE**

To request an API access token, use the client credentials to get a token to access NVIDIA Run:ai using the [Tokens](api:main-api:POST/api/v2/token) API. For example:

```bash
# Replace <COMPANY_URL> with the NVIDIA Run:ai user interface hostname.
curl -X POST 'https://<COMPANY_URL>/api/v2/token' \
  --header 'Accept: */*' \
  --header 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode 'grant_type=client_credentials' \
  --data-urlencode 'client_id=<CLIENT ID>' \
  --data-urlencode 'client_secret=<CLIENT SECRET>'
```

## Step 2: Understanding the Networking Configuration

Networking is set under `metadata.configuration.networking` in the submit request (`POST /api/v2/workloads`). It is a list of endpoints. Each endpoint has the Service it exposes and an `externalAccess` object that publishes a host name. Authorization is set per Service. The following outline shows the structure:

```text
metadata.configuration.networking[]
  services[]
    spec or ref            the Service to expose (create a new one, or reference an existing one)
    authorization          optional; turns on the authentication proxy
      authorizationType      authenticatedUsers | authorizedUsers | authorizedGroups
      authorizedUsers        list of users or service accounts (required for authorizedUsers)
      authorizedGroups       list of group names (required for authorizedGroups)
      forceJsonResponse      optional; the proxy returns errors as JSON instead of an HTML page
  externalAccess           how the endpoint is published, one of:
    ingress | route        Kubernetes Ingress or OpenShift Route (use one of the two)
    httpRoute              Gateway API HTTPRoute (can be set alone or next to either)
```

Use the following options to choose the access level:

* **No `authorization` object** - Anyone with the URL can call the endpoint, for example behind your own gateway policy.
* **`authenticatedUsers`** - Any signed-in NVIDIA Run:ai user, or any holder of an NVIDIA Run:ai access token, can call the endpoint.
* **`authorizedUsers`** - Only listed users or service accounts can call the endpoint. Set the `authorizedUsers` list.
* **`authorizedGroups`** - Only members of listed groups can call the endpoint. Set the `authorizedGroups` list.

<Warning>

**Important**

Check these rules before you submit:

* An endpoint can create or reference only one Service.
* A `ref` Service must have `authorization`. A `spec` Service can omit it, and the endpoint is then open.
* `authorizationType` is required when a Service has `authorization`.
* Only the list that `authorizationType` selects can have values. `authenticatedUsers` requires both lists to be empty.
* Each group name in `authorizedGroups` is 2 to 64 characters. It starts and ends with a letter or digit, and it can contain letters, digits, `-`, `_`, and `.`.
* For `httpRoute`, `parentRefs` must name a Gateway that exists in your cluster.
* To add networking to a workload that is already running, or to change it, send an update request, as described in [Adding Networking to an Existing Workload](workload-endpoint-authorization.md#adding-networking-to-an-existing-workload). An update request that does not include `networking` keeps the existing networking configuration.

The API rejects a request with more than one Service per endpoint. The cluster validates the authorization rules when it creates the workload. If the cluster rejects them, the submit request still succeeds. The workload then reports `syncInfo.status` as `Failed`, with the validation error in `syncInfo.message`.

</Warning>

### How the Authorization Works

When a Service has `authorization`, NVIDIA Run:ai creates an authentication proxy in front of your Service. When the endpoint publishes a route, the proxy sits between the route and your Service:

1. A request without a valid session or token is redirected to the NVIDIA Run:ai login page. When `forceJsonResponse` is `true`, the proxy returns a JSON error instead of a redirect.
2. A request with a signed-in session, or with a valid NVIDIA Run:ai access token in the `Authorization: Bearer` header, is checked against the policy.
3. The policy lets the request through when it matches: any signed-in user, a listed user, or a member of a listed group.

Without `authorization`, no proxy is created, and a published route sends traffic straight to your Service.

## Step 3: Submitting a Workload with a Protected Endpoint

The following example submits a small web server and exposes it to any signed-in NVIDIA Run:ai user. Replace the following parameters:

* `<COMPANY-URL>` - The link to the NVIDIA Run:ai user interface.
* `<TOKEN>` - The API access token obtained in [Step 1](workload-endpoint-authorization.md#step-1-creating-a-user-access-key).
* `<PROJECT-ID>` - The ID of the project the workload runs in. You can get the project ID through the [Get Projects](api:main-api:GET/api/v1/org-unit/projects) API.
* `<GATEWAY-NAME>` and `<GATEWAY-NAMESPACE>` - The Gateway that publishes the endpoint. Contact your administrator to obtain the correct values.
* `<YOUR-DOMAIN>` - The domain that resolves to the cluster. The full host name in this example is `my-app.<YOUR-DOMAIN>`.

<Tabs>

<Tab title="Gateway API HTTPRoute">

```bash
curl -L 'https://<COMPANY-URL>/api/v2/workloads' \
-H 'Content-Type: application/json' \
-H 'Authorization: Bearer <TOKEN>' \
-d '{
  "metadata": {
    "name": "my-app",
    "projectId": "<PROJECT-ID>",
    "configuration": {
      "networking": [{
        "services": [{
          "spec": {
            "name": "my-app-ext",
            "type": "ClusterIP",
            "selector": { "app": "my-app" },
            "ports": [{ "name": "http", "port": 8000, "targetPort": 8000, "protocol": "TCP" }]
          },
          "authorization": { "authorizationType": "authenticatedUsers" }
        }],
        "externalAccess": {
          "httpRoute": {
            "apiVersion": "gateway.networking.k8s.io/v1",
            "kind": "HTTPRoute",
            "metadata": { "name": "my-app-route" },
            "spec": {
              "parentRefs": [{ "name": "<GATEWAY-NAME>", "namespace": "<GATEWAY-NAMESPACE>" }],
              "hostnames": ["my-app.<YOUR-DOMAIN>"],
              "rules": [{
                "matches": [{ "path": { "type": "PathPrefix", "value": "/" } }],
                "backendRefs": [{ "name": "my-app-ext", "port": 8000 }]
              }]
            }
          }
        }
      }]
    }
  },
  "manifest": {
    "apiVersion": "apps/v1",
    "kind": "Deployment",
    "metadata": { "name": "my-app" },
    "spec": {
      "replicas": 1,
      "selector": { "matchLabels": { "app": "my-app" } },
      "template": {
        "metadata": { "labels": { "app": "my-app" } },
        "spec": {
          "containers": [{
            "name": "web",
            "image": "python:3.12-slim",
            "command": ["python", "-m", "http.server", "8000"],
            "ports": [{ "containerPort": 8000 }]
          }]
        }
      }
    }
  }
}'
```

</Tab>

<Tab title="Kubernetes Ingress">

Use the same request as the Gateway API HTTPRoute tab. Replace `externalAccess` with the following. The `authorization` object does not change.

```json
"externalAccess": {
  "ingress": {
    "apiVersion": "networking.k8s.io/v1",
    "kind": "Ingress",
    "metadata": { "name": "my-app-ingress" },
    "spec": {
      "rules": [{
        "host": "my-app.<YOUR-DOMAIN>",
        "http": {
          "paths": [{
            "path": "/",
            "pathType": "Prefix",
            "backend": { "service": { "name": "my-app-ext", "port": { "number": 8000 } } }
          }]
        }
      }]
    }
  }
}
```

</Tab>

<Tab title="OpenShift Route">

Use the same request as the Gateway API HTTPRoute tab. Replace `externalAccess` with the following. The `authorization` object does not change.

```json
"externalAccess": {
  "route": {
    "apiVersion": "route.openshift.io/v1",
    "kind": "Route",
    "metadata": { "name": "my-app-route" },
    "spec": {
      "host": "my-app.<YOUR-DOMAIN>",
      "to": { "kind": "Service", "name": "my-app-ext" },
      "port": { "targetPort": "http" }
    }
  }
}
```

</Tab>

</Tabs>

## Step 4: Restricting Access to Users or Groups

To limit the endpoint to specific users or service accounts, replace the `authorization` object in the request with the following:

```json
"authorization": {
  "authorizationType": "authorizedUsers",
  "authorizedUsers": ["user.a@example.com", "user.b@example.com"]
}
```

To limit the endpoint to members of specific groups, replace the `authorization` object with the following:

```json
"authorization": {
  "authorizationType": "authorizedGroups",
  "authorizedGroups": ["ml-team", "data-scientists"]
}
```

For API clients that expect JSON errors, add `"forceJsonResponse": true` to the `authorization` object.

## Step 5: Protecting a Service Your Workload Creates

Some workloads create their own Service, for example a Knative service or a workload that an operator manages. To publish and protect that Service instead of creating a new one, use `ref` with the name and port of the existing Service. `authorization` is required with `ref`. The following example shows the `services` entry:

```json
"services": [{
  "ref": { "name": "<EXISTING-SERVICE-NAME>", "port": 8000 },
  "authorization": { "authorizationType": "authenticatedUsers" }
}]
```

Point `backendRefs` (HTTPRoute), `backend.service` (Ingress), or `to` (Route) in `externalAccess` at the same Service name.

## Step 6: Calling the Protected Endpoint

The following callers can reach the endpoint:

* **Browser** - Open `https://my-app.<YOUR-DOMAIN>/` and sign in to NVIDIA Run:ai. Users that match the policy see the application. Other users are refused.
* **Script or API client** - Send the access token in the `Authorization` header. The request succeeds when the token's user matches the policy.

  ```bash
  curl -H "Authorization: Bearer <TOKEN>" https://my-app.<YOUR-DOMAIN>/
  ```

* **No token** - The request is redirected to the NVIDIA Run:ai login page. With `forceJsonResponse` set to `true`, the proxy returns a JSON error instead.

  ```bash
  curl -i https://my-app.<YOUR-DOMAIN>/
  ```

## Adding Networking to an Existing Workload

To expose a workload that is already running, for example one that you submitted from the UI or the CLI, send an update request with the [Update workload spec](api:main-api:PUT/api/v2/workloads/{WorkloadV2Id}) API (`PUT /api/v2/workloads/<WORKLOAD-ID>`). Use the workload ID that the submit request returns in `metadata.id`, or get it from the workload details in the UI. The request body contains the same `manifest` that you submitted, together with the `metadata.configuration.networking` configuration from [Step 3](workload-endpoint-authorization.md#step-3-submitting-a-workload-with-a-protected-endpoint). To protect a Service that the workload already creates, use the `ref` form from [Step 5](workload-endpoint-authorization.md#step-5-protecting-a-service-your-workload-creates).

## Cleaning Up

To remove the endpoint, delete the workload with the [Delete a Workload](api:main-api:DELETE/api/v2/workloads/{WorkloadV2Id}) API. Use the workload ID that the submit request in [Step 3](workload-endpoint-authorization.md#step-3-submitting-a-workload-with-a-protected-endpoint) returns in `metadata.id`.
