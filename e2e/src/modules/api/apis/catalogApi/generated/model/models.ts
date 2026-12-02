import localVarRequest from 'request';

export * from './catalogSettingsGetResponse';
export * from './catalogSettingsKeyEnum';
export * from './complianceIssues';
export * from './complianceIssuesComplianceIssuesInner';
export * from './enableNgcIntegrationSetting';
export * from './getEnableNgcIntegration';
export * from './getEnableNgcIntegrationValue';
export * from './helmChart';
export * from './helmChartListResponse';
export * from './helmChartVersion';
export * from './helmRepo';
export * from './helmRepoCreationRequest';
export * from './helmRepoListResponse';
export * from './helmRepoUpdateRequest';
export * from './httpResponse';
export * from './huggingFaceModelItem';
export * from './huggingFaceModelSearchResults';
export * from './imageTags';
export * from './imagesListResponse';
export * from './modelError';
export * from './modelMemoryLayout';
export * from './modelMemoryRequest';
export * from './modelMemoryResponse';
export * from './modelMemoryResponseRuntime';
export * from './modelMemoryRuntime';
export * from './recommendation';
export * from './recommendationAllocationType';
export * from './recommendationRequest';
export * from './recommendationResponse';
export * from './recommendationResponseResultsInner';
export * from './recommendationResult';
export * from './recommendationResultRecommendation';
export * from './recommendationStatus';
export * from './registryIntegration';
export * from './registryIntegrationCreationRequest';
export * from './registryIntegrationListResponse';
export * from './registryIntegrationUpdateRequest';
export * from './scopeType';
export * from './submissionError';
export * from './updateCatalogSettingByKeyRequest';

import * as fs from 'fs';

export interface RequestDetailedFile {
    value: Buffer;
    options?: {
        filename?: string;
        contentType?: string;
    }
}

export type RequestFile = string | Buffer | fs.ReadStream | RequestDetailedFile;


import { CatalogSettingsGetResponse } from './catalogSettingsGetResponse';
import { CatalogSettingsKeyEnum } from './catalogSettingsKeyEnum';
import { ComplianceIssues } from './complianceIssues';
import { ComplianceIssuesComplianceIssuesInner } from './complianceIssuesComplianceIssuesInner';
import { EnableNgcIntegrationSetting } from './enableNgcIntegrationSetting';
import { GetEnableNgcIntegration } from './getEnableNgcIntegration';
import { GetEnableNgcIntegrationValue } from './getEnableNgcIntegrationValue';
import { HelmChart } from './helmChart';
import { HelmChartListResponse } from './helmChartListResponse';
import { HelmChartVersion } from './helmChartVersion';
import { HelmRepo } from './helmRepo';
import { HelmRepoCreationRequest } from './helmRepoCreationRequest';
import { HelmRepoListResponse } from './helmRepoListResponse';
import { HelmRepoUpdateRequest } from './helmRepoUpdateRequest';
import { HttpResponse } from './httpResponse';
import { HuggingFaceModelItem } from './huggingFaceModelItem';
import { HuggingFaceModelSearchResults } from './huggingFaceModelSearchResults';
import { ImageTags } from './imageTags';
import { ImagesListResponse } from './imagesListResponse';
import { ModelError } from './modelError';
import { ModelMemoryLayout } from './modelMemoryLayout';
import { ModelMemoryRequest } from './modelMemoryRequest';
import { ModelMemoryResponse } from './modelMemoryResponse';
import { ModelMemoryResponseRuntime } from './modelMemoryResponseRuntime';
import { ModelMemoryRuntime } from './modelMemoryRuntime';
import { Recommendation } from './recommendation';
import { RecommendationAllocationType } from './recommendationAllocationType';
import { RecommendationRequest } from './recommendationRequest';
import { RecommendationResponse } from './recommendationResponse';
import { RecommendationResponseResultsInner } from './recommendationResponseResultsInner';
import { RecommendationResult } from './recommendationResult';
import { RecommendationResultRecommendation } from './recommendationResultRecommendation';
import { RecommendationStatus } from './recommendationStatus';
import { RegistryIntegration } from './registryIntegration';
import { RegistryIntegrationCreationRequest } from './registryIntegrationCreationRequest';
import { RegistryIntegrationListResponse } from './registryIntegrationListResponse';
import { RegistryIntegrationUpdateRequest } from './registryIntegrationUpdateRequest';
import { ScopeType } from './scopeType';
import { SubmissionError } from './submissionError';
import { UpdateCatalogSettingByKeyRequest } from './updateCatalogSettingByKeyRequest';

/* tslint:disable:no-unused-variable */
let primitives = [
                    "string",
                    "boolean",
                    "double",
                    "integer",
                    "long",
                    "float",
                    "number",
                    "any"
                 ];

let enumsMap: {[index: string]: any} = {
        "CatalogSettingsKeyEnum": CatalogSettingsKeyEnum,
        "RecommendationAllocationType": RecommendationAllocationType,
        "RecommendationStatus": RecommendationStatus,
        "ScopeType": ScopeType,
}

let typeMap: {[index: string]: any} = {
    "CatalogSettingsGetResponse": CatalogSettingsGetResponse,
    "ComplianceIssues": ComplianceIssues,
    "ComplianceIssuesComplianceIssuesInner": ComplianceIssuesComplianceIssuesInner,
    "EnableNgcIntegrationSetting": EnableNgcIntegrationSetting,
    "GetEnableNgcIntegration": GetEnableNgcIntegration,
    "GetEnableNgcIntegrationValue": GetEnableNgcIntegrationValue,
    "HelmChart": HelmChart,
    "HelmChartListResponse": HelmChartListResponse,
    "HelmChartVersion": HelmChartVersion,
    "HelmRepo": HelmRepo,
    "HelmRepoCreationRequest": HelmRepoCreationRequest,
    "HelmRepoListResponse": HelmRepoListResponse,
    "HelmRepoUpdateRequest": HelmRepoUpdateRequest,
    "HttpResponse": HttpResponse,
    "HuggingFaceModelItem": HuggingFaceModelItem,
    "HuggingFaceModelSearchResults": HuggingFaceModelSearchResults,
    "ImageTags": ImageTags,
    "ImagesListResponse": ImagesListResponse,
    "ModelError": ModelError,
    "ModelMemoryLayout": ModelMemoryLayout,
    "ModelMemoryRequest": ModelMemoryRequest,
    "ModelMemoryResponse": ModelMemoryResponse,
    "ModelMemoryResponseRuntime": ModelMemoryResponseRuntime,
    "ModelMemoryRuntime": ModelMemoryRuntime,
    "Recommendation": Recommendation,
    "RecommendationRequest": RecommendationRequest,
    "RecommendationResponse": RecommendationResponse,
    "RecommendationResponseResultsInner": RecommendationResponseResultsInner,
    "RecommendationResult": RecommendationResult,
    "RecommendationResultRecommendation": RecommendationResultRecommendation,
    "RegistryIntegration": RegistryIntegration,
    "RegistryIntegrationCreationRequest": RegistryIntegrationCreationRequest,
    "RegistryIntegrationListResponse": RegistryIntegrationListResponse,
    "RegistryIntegrationUpdateRequest": RegistryIntegrationUpdateRequest,
    "SubmissionError": SubmissionError,
    "UpdateCatalogSettingByKeyRequest": UpdateCatalogSettingByKeyRequest,
}

export class ObjectSerializer {
    public static findCorrectType(data: any, expectedType: string) {
        if (data == undefined) {
            return expectedType;
        } else if (primitives.indexOf(expectedType.toLowerCase()) !== -1) {
            return expectedType;
        } else if (expectedType === "Date") {
            return expectedType;
        } else {
            if (enumsMap[expectedType]) {
                return expectedType;
            }

            if (!typeMap[expectedType]) {
                return expectedType; // w/e we don't know the type
            }

            // Check the discriminator
            let discriminatorProperty = typeMap[expectedType].discriminator;
            if (discriminatorProperty == null) {
                return expectedType; // the type does not have a discriminator. use it.
            } else {
                if (data[discriminatorProperty]) {
                    var discriminatorType = data[discriminatorProperty];
                    if(typeMap[discriminatorType]){
                        return discriminatorType; // use the type given in the discriminator
                    } else {
                        return expectedType; // discriminator did not map to a type
                    }
                } else {
                    return expectedType; // discriminator was not present (or an empty string)
                }
            }
        }
    }

    public static serialize(data: any, type: string) {
        if (data == undefined) {
            return data;
        } else if (primitives.indexOf(type.toLowerCase()) !== -1) {
            return data;
        } else if (type.lastIndexOf("Array<", 0) === 0) { // string.startsWith pre es6
            let subType: string = type.replace("Array<", ""); // Array<Type> => Type>
            subType = subType.substring(0, subType.length - 1); // Type> => Type
            let transformedData: any[] = [];
            for (let index = 0; index < data.length; index++) {
                let datum = data[index];
                transformedData.push(ObjectSerializer.serialize(datum, subType));
            }
            return transformedData;
        } else if (type === "Date") {
            return data.toISOString();
        } else {
            if (enumsMap[type]) {
                return data;
            }
            if (!typeMap[type]) { // in case we dont know the type
                return data;
            }

            // Get the actual type of this object
            type = this.findCorrectType(data, type);

            // get the map for the correct type.
            let attributeTypes = typeMap[type].getAttributeTypeMap();
            let instance: {[index: string]: any} = {};
            for (let index = 0; index < attributeTypes.length; index++) {
                let attributeType = attributeTypes[index];
                instance[attributeType.baseName] = ObjectSerializer.serialize(data[attributeType.name], attributeType.type);
            }
            return instance;
        }
    }

    public static deserialize(data: any, type: string) {
        // polymorphism may change the actual type.
        type = ObjectSerializer.findCorrectType(data, type);
        if (data == undefined) {
            return data;
        } else if (primitives.indexOf(type.toLowerCase()) !== -1) {
            return data;
        } else if (type.lastIndexOf("Array<", 0) === 0) { // string.startsWith pre es6
            let subType: string = type.replace("Array<", ""); // Array<Type> => Type>
            subType = subType.substring(0, subType.length - 1); // Type> => Type
            let transformedData: any[] = [];
            for (let index = 0; index < data.length; index++) {
                let datum = data[index];
                transformedData.push(ObjectSerializer.deserialize(datum, subType));
            }
            return transformedData;
        } else if (type === "Date") {
            return new Date(data);
        } else {
            if (enumsMap[type]) {// is Enum
                return data;
            }

            if (!typeMap[type]) { // dont know the type
                return data;
            }
            let instance = new typeMap[type]();
            let attributeTypes = typeMap[type].getAttributeTypeMap();
            for (let index = 0; index < attributeTypes.length; index++) {
                let attributeType = attributeTypes[index];
                instance[attributeType.name] = ObjectSerializer.deserialize(data[attributeType.baseName], attributeType.type);
            }
            return instance;
        }
    }
}

export interface Authentication {
    /**
    * Apply authentication settings to header and query params.
    */
    applyToRequest(requestOptions: localVarRequest.Options): Promise<void> | void;
}

export class HttpBasicAuth implements Authentication {
    public username: string = '';
    public password: string = '';

    applyToRequest(requestOptions: localVarRequest.Options): void {
        requestOptions.auth = {
            username: this.username, password: this.password
        }
    }
}

export class HttpBearerAuth implements Authentication {
    public accessToken: string | (() => string) = '';

    applyToRequest(requestOptions: localVarRequest.Options): void {
        if (requestOptions && requestOptions.headers) {
            const accessToken = typeof this.accessToken === 'function'
                            ? this.accessToken()
                            : this.accessToken;
            requestOptions.headers["Authorization"] = "Bearer " + accessToken;
        }
    }
}

export class ApiKeyAuth implements Authentication {
    public apiKey: string = '';

    constructor(private location: string, private paramName: string) {
    }

    applyToRequest(requestOptions: localVarRequest.Options): void {
        if (this.location == "query") {
            (<any>requestOptions.qs)[this.paramName] = this.apiKey;
        } else if (this.location == "header" && requestOptions && requestOptions.headers) {
            requestOptions.headers[this.paramName] = this.apiKey;
        } else if (this.location == 'cookie' && requestOptions && requestOptions.headers) {
            if (requestOptions.headers['Cookie']) {
                requestOptions.headers['Cookie'] += '; ' + this.paramName + '=' + encodeURIComponent(this.apiKey);
            }
            else {
                requestOptions.headers['Cookie'] = this.paramName + '=' + encodeURIComponent(this.apiKey);
            }
        }
    }
}

export class OAuth implements Authentication {
    public accessToken: string = '';

    applyToRequest(requestOptions: localVarRequest.Options): void {
        if (requestOptions && requestOptions.headers) {
            requestOptions.headers["Authorization"] = "Bearer " + this.accessToken;
        }
    }
}

export class VoidAuth implements Authentication {
    public username: string = '';
    public password: string = '';

    applyToRequest(_: localVarRequest.Options): void {
        // Do nothing
    }
}

export type Interceptor = (requestOptions: localVarRequest.Options) => (Promise<void> | void);
