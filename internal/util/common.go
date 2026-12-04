// Copyright © 2026. Citrix Systems, Inc.

package util

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	ccadmins "github.com/citrix/citrix-daas-rest-go/ccadmins"
	citrixorchestration "github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	"github.com/citrix/citrix-daas-rest-go/citrixquickcreate"
	"github.com/citrix/citrix-daas-rest-go/citrixquickdeploy"
	citrixstorefrontclient "github.com/citrix/citrix-daas-rest-go/citrixstorefront/apis"
	citrixstorefront "github.com/citrix/citrix-daas-rest-go/citrixstorefront/models"
	citrixdaasclient "github.com/citrix/citrix-daas-rest-go/client"
	"github.com/citrix/citrix-daas-rest-go/globalappconfiguration"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// DebugMode is set by main when the provider runs under a debugger (-debug). It relaxes select value validators.
var DebugMode bool

// AWS Role ARN Regex
const AwsRoleArnRegex string = `^arn:aws(-us-gov)?:iam::[0-9]{12}:role\/[a-zA-Z0-9+=,.@\-_]{1,64}$`

// Aws Access Key Id Regex
const AwsAccessKeyIdRegex string = `^[\w]+$`

// Aws Region Regex
const AwsRegionRegex string = `^[a-zA-Z0-9\-]+$`

// Aws Security Group ID Regex
const AwsSecurityGroupId = `^sg-[a-zA-Z0-9]+$`

// Aws Directory ID Regex
const AwsDirectoryId = `^d-[a-zA-Z0-9]+$`

// Aws Directory ID Regex
const AwsSubnetIdFormat = `^subnet-[a-zA-Z0-9]+$`

// Domain FQDN
const DomainFqdnRegex string = `^(([a-zA-Z0-9-_]){1,63}\.)+[a-zA-Z]{2,63}$`

// Domain Regex with http/https
const DomainRegexWithProtocol string = `^(http:\/\/|https:\/\/)(([a-zA-Z0-9-_]){1,63}\.)+[a-zA-Z]{2,63}$`

// Lowercase Regex
const LowerCaseRegex string = `^[^A-Z]*$`

// SAM
const SamRegex string = `(^(([a-zA-Z0-9-_]){1,63}\.)+[a-zA-Z]{2,63}|^[a-zA-Z][a-zA-Z0-9\-_]{0,61}[a-zA-Z0-9])\\[^"\/\[\]:;\|=,\+\*\?<>]+$`

// UPN
const UpnRegex string = `^[^@]+@\b(([a-zA-Z0-9-_]){1,63}\.)+[a-zA-Z]{2,63}$`

const SamAndUpnRegex string = SamRegex + `|` + UpnRegex

// Azure AD / EntraID group or user OID identifier
// Format: OID:/azuread/<objectId>
const AzureAdOidRegex string = `^OID:/azuread/[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`

const SamUpnSidOidRegex string = SamRegex + `|` + UpnRegex + `|` + ActiveDirectorySidRegex + `|` + AzureAdOidRegex

// SAM
const ComputerAccountRegex string = `^[a-zA-Z0-9\-_]{0,61}[a-zA-Z0-9]\\\w[\w\.\- ]+\$$`

// GUID
const GuidRegex string = `^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}[}]?$`

// GUID
const StoreFrontServerIdRegex string = `^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}[0-9]+[}]?$`

// IPv4
const IPv4Regex string = `^((25[0-5]|(2[0-4]|1\d|[1-9]|)\d)\.?\b){4}$`

// Host name or IP address with an optional port, and no scheme or path
const HostWithOptionalPortRegex string = `^[^:/]+(:\d{1,5})?$`

// IPv4 with https
const IPv4RegexWithProtocol string = `^(http|https)://((25[0-5]|(2[0-4]|1\d|[1-9]|)\d)\.?\b){4}$`

// AWS Network Name
const AwsNetworkNameRegex string = `^(\d{1,3}\.){3}\d{1,3}` + "`" + `/\d{1,3}\s\(vpc-.+\)$`

// Date YYYY-MM-DD
const DateRegex string = `^\d{4}-\d{2}-\d{2}$`

// Time HH:MM
const TimeRegex string = `^([0-1][0-9]|2[0-3]):[0-5][0-9]$`

// Time with seconds HH:MM:SS
const TimeWithSecondsRegex string = `^([0-1][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]$`

// TimeSpan dd.HH:MM:SS
const TimeSpanRegex string = `^(\d+)\.((\d)|(1\d)|(2[0-3])):((\d)|[1-5][0-9]):((\d)|[1-5][0-9])$`

// ID of the Default Site Policy Set for delivery group operation
const DefaultSitePolicySetIdForDeliveryGroup string = "00000000-0000-0000-0000-000000000000"

// Url Ending Forward Slash Regex
const UrlValidator string = `^https?://.*\/$`

// SSL Thumbprint
const SslThumbprintRegex string = `^([0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`

// AWS EC2 Instance Type
const AwsEc2InstanceTypeRegex string = `^[a-z0-9]{1,15}\.[a-z0-9]{1,15}$`

// Active Directory Sid
const ActiveDirectorySidRegex string = `^S-1-5-((32-\d*)|(21-\d*-\d*-\d*-\d*))$`

// AWS Machine Image ID REGEX
const AwsAmiRegex string = `^ami-[0-9a-f]{8,17}$`

// AWS Workspace Image ID REGEX
const AwsWsiRegex string = `^wsi-[0-9a-z]{9,63}$`

const AwsAmiAndWsiRegex string = `^ami-[0-9a-f]{8,17}$|^wsi-[0-9a-z]{9,63}$`

// OU Path
const OuPathFormat string = `^OU=.+,DC=.+$`

// Email REGEX
const EmailRegex string = `^[\w-\.]+@([\w-]+\.)+[\w-]+$`

// Okta Domain REGEX
const OktaDomainRegex string = `\.okta\.com$|\.okta-eu\.com$|\.oktapreview\.com$`

// Application Category Path
const AppCategoryPathRegex string = `^([^<>|*?":/\\]+\\)*[^<>|*?":/\\]+\\?$|^$`

// SAML 2.0 Identity Provider Certificate REGEX
const SamlIdpCertRegex string = `\.[Pp][Ee][Mm]$|\.[Cc][Rr][Tt]$|\.[Cc][Ee][Rr]$`

// Admin Folder Path
const AdminFolderPathWithBackslashRegex string = `^[^\\].*[^\\]$`
const AdminFolderPathSpecialCharactersRegex string = `^[^\/;:#.*?=<>|[\](){}"'\` + "`~]+$"

// String REGEX without trailing and leading whitespace
const StringWithoutTrailingLeadingWhitespaceRegex string = `^\S(.*\S)?$`

// Check if it does not contain path separator
const NoPathRegex = `^[^\\/]*$`

// GAC Category Name
const GacCategoryNameRegex string = `^(root|[A-Z][a-z ]*)$`

// CORS URL regex of in Site Settings
const CorsSiteSettingUrlRegex string = `^(https?:\/\/)([^/?#:]+)(:\d+)?([^/\\])$`

// NOT_EXIST error code
const NOT_EXIST string = "NOT_EXIST"

// Not Available string value
const NotAvailableValue string = "N/A"

// ID of the All Scope
const AllScopeId string = "00000000-0000-0000-0000-000000000000"

// Default for HomeZone in citrix_application
const DefaultHomeZone = "00000000-0000-0000-0000-000000000000"

// ID of the Citrix Managed Users Scope
const CtxManagedScopeId string = "f71a1148-7030-467a-a6d3-4a6bcf6a6532"

// ID of the Any Scope
const AnyScopeId string = "bb6cb365-909d-468e-8895-061a3e910b95"

// Regex for uppercase letters only
const UpperCaseRegex string = `^[A-Z]+$`

// Regex for numbers only
const NumbersRegex string = `^[0-9]+$`

// Restricted permissions in the cloud
var RestrictedPermissionsInCloud = map[string]bool{
	"Admin_FullControl":                 true,
	"C365_EA_Acct":                      true,
	"C365_EA_Broker":                    true,
	"C365_EA_Hyp":                       true,
	"C365_EA_Prov":                      true,
	"Configuration_Read":                true,
	"Configuration_Unrestricted_Write":  true,
	"Controller_EditProperties":         true,
	"Controllers_Remove":                true,
	"Database_Read":                     true,
	"Director_Admin":                    true,
	"EA_Acct":                           true,
	"EA_Broker":                         true,
	"EA_Hyp":                            true,
	"EA_Prov":                           true,
	"EdgeService_Admin":                 true,
	"Licensing_ChangeLicenseServer":     true,
	"Licensing_EditLicensingProperties": true,
	"Licensing_Read ":                   true,
	"Logging_Delete":                    true,
	"Orchestration_RestApi":             true,
	"Paladin_Admin":                     true,
	"PerformUpgrade":                    true,
	"PVS_Admin":                         true,
	"Trust_ServiceKeys":                 true,
}

// Username for decoupled workspaces
const UsernameForDecoupledWorkspaces string = "[UNDEFINED]"

// Default QuickCreateService AWS Workspaces Scale Settings
const DefaultQcsAwsWorkspacesSessionIdleTimeoutMinutes int64 = 15
const DefaultQcsAwsWorkspacesOffPeakDisconnectTimeoutMinutes int64 = 15
const DefaultQcsAwsWorkspacesOffPeakLogOffTimeoutMinutes int64 = 5
const DefaultQcsAwsWorkspacesOffPeakBufferSizePercent int64 = 0

// Resource Types
const SharedSubscriptionResourceType = "sharedsubscription"
const ImageVersionResourceType string = "ImageVersion"
const RegionResourceType string = "Region"
const ServiceOfferingResourceType string = "ServiceOffering"
const SnapshotResourceType string = "Snapshot"
const VhdResourceType string = "Vhd"
const VirtualPrivateCloudResourceType string = "VirtualPrivateCloud"
const VirtualMachineResourceType string = "Vm"
const TemplateResourceType string = "Template"
const StorageResourceType string = "Storage"
const NetworkResourceType string = "Network"
const ClusterResourceType string = "Cluster"
const NamespaceResourceType string = "Namespace"
const SecurityGroupResourceType = "SecurityGroup"
const HostResourceType = "Host"
const HostGroupResourceType = "HostGroup"
const LaunchTemplateResourceType = "LaunchTemplate"
const LaunchTemplateVersionResourceType = "LaunchTemplateVersion"

// Azure Storage Types
const StandardLRS = "Standard_LRS"
const StandardSSDLRS = "StandardSSD_LRS"
const Premium_LRS = "Premium_LRS"
const AzureEphemeralOSDisk = "Azure_Ephemeral_OS_Disk"

// Azure License Types
const WindowsClientLicenseType string = "Windows_Client"
const WindowsServerLicenseType string = "Windows_Server"

// Authentication Modes

const UserAssignedManagedIdentity = "UserAssignedManagedIdentity"
const AppClientSecret = "AppClientSecret"
const SystemAssignedManagedIdentity = "SystemAssignedManagedIdentity"

// GAC
const AssignmentPriority = 0
const GacAppName = "Workspace"
const GacTestChannelShortName = "testrolloutchannel1"
const GacTestChannelName = "Test Rollout Channel 1"

const SensitiveFieldMaskedValue = "*****"

const ProviderInitializationErrorMsg = "Provider initialization error"
const MissingProviderClientIdAndSecretErrorMsg = "client_id and client_secret fields must be set in the provider configuration to manage this resource via terraform."

const CitrixGatewayConnections = "Citrix Gateway connections"
const NonCitrixGatewayConnections = "Non-Citrix Gateway Connections"

const MetadataTerraformName = "ManagedBy"
const MetadataTerrafomValue = "Terraform"
const MetadataHypervisorSecretExpirationDateName = "Citrix_Orchestration_Hypervisor_Secret_Expiration_Date"
const MetadataCitrixOrchestrationHypervisorSecretAllowEdit = "Citrix_Orchestration_Hypervisor_Secret_Allow_Edit"
const MetadataCitrixPrefix = "citrix_"
const MetadataImageManagementPrepPrefix = "imagemanagementprep_"
const MetadataTaskDataPrefix = "taskdata_"
const MetadataTaskStatePrefix = "taskstate_"

const ReplicaRatio = "SharedImageGalleryReplicaRatio"
const ReplicaMaximum = "SharedImageGalleryReplicaMaximum"
const SharedGallery = "UseSharedImageGallery"

const DDCVersionToCreateServiceAccountWithAsync int32 = 125
const AutoscalePluginCloudOrchestrationApiVersion int32 = 125
const AutoscalePluginOnpremOrchestrationApiVersion int32 = 124
const AutoscalePluginProductMajorVersion = 7
const AutoscalePluginProductMinorVersion = 44
const DDCVersion125 = 125
const DDCVersion126 = 126

// Scopable tags, carried by CVAD 2611 on-premises.
const ScopableTagsCloudOrchestrationApiVersion int32 = 131
const ScopableTagsOnPremOrchestrationApiVersion int32 = 131
const ScopableTagsProductMajorVersion = 7
const ScopableTagsProductMinorVersion = 49

// Scopable zones, carried by CVAD 2511 on-premises. Cloud gained them in Orchestration 127 and is not version checked.
const ScopableZonesOnPremOrchestrationApiVersion int32 = 127
const ScopableZonesProductMajorVersion = 7
const ScopableZonesProductMinorVersion = 46

// Names of the features reported by the site, for use with CitrixDaasClient.IsFeatureEnabled.
const FeatureScopableTags = "ScopableTags"

// CC Admin User
const AdminUserMonitorAccessPolicySuffix = " - Access to 'Monitor' tab only"

var PlatformSettingsAssignedTo = []string{"AllUsersNoAuthentication"}

// Service Account
const ServiceAccountAzureADDeviceManagementCapability = "AzureADDeviceManagement"
const ServiceAccountIntuneEnrolledDeviceManagementCapability = "IntuneDeviceManagement"

// CMA Master Image
const HypervGen1 = "V1"
const HypervGen2 = "V2"
const OSPlatform_Windows = "Windows"
const OSPlatform_Linux = "Linux"

const MachineCatalogServiceOfferingSupportsSpotVm = "SupportsSpotVM"
const MachineCatalogServiceOfferingSupportedInstanceMarketTypes = "SupportedInstanceMarketTypes"
const MachineCatalogBackupVmConfigurationTypeRegular = "Regular"
const MachineCatalogBackupVmConfigurationTypeSpot = "Spot"
const MachineCatalogCustomPropertyBackupVmConfiguration = "BackupVmConfiguration"

// Hypervisor
const AmazonWorkSpacesCoreRoleBasedAuthKeyAndSecret = "role_based_auth"

// Escaped unicode null characters
var EscapedUnicodeNullCharacters = []string{"\u0000", "\x00"}

// <summary>
// Helper function to validate if a string is a valid UUID or null
// </summary>
// <param name="u">String to validate</param>
// <returns>True if string is a valid UUID, or is null. False if otherwise.</returns>
func IsValidUUIDorNull(u basetypes.StringValue) bool {
	if u.IsNull() {
		return true
	}
	return IsValidUUID(u.ValueString())
}

// <summary>
// Helper function to validate if a string is a valid UUID
// </summary>
// <param name="u">String to validate</param>
// <returns>True if string is a valid UUID. False if otherwise.</returns>
func IsValidUUID(u string) bool {
	_, err := uuid.Parse(u)
	return err == nil
}

// noClientErrorDetails is reported by the Read*Error helpers when they are given a nil error.
const noClientErrorDetails = "no error details are available"

// <summary>
// Helper function to read inner error message from a generic error returned from citrix-daas-rest-go
// </summary>
// <param name="err">Generic error returned from citrix-daas-rest-go</param>
// <returns>Inner error message</returns>
func ReadClientError(err error) string {
	if err == nil {
		return noClientErrorDetails
	}
	genericOpenApiError := &citrixorchestration.GenericOpenAPIError{}
	ok := errors.As(err, &genericOpenApiError)
	if !ok {
		return err.Error()
	}
	msg := genericOpenApiError.Body()
	if msg != nil {
		var msgObj citrixorchestration.ErrorData
		unmarshalError := json.Unmarshal(msg, &msgObj)
		if unmarshalError != nil || msgObj.GetErrorMessage() == "" {
			return err.Error()
		}
		return msgObj.GetErrorMessage()
	}

	return err.Error()
}

func ReadGacError(err error) string {
	if err == nil {
		return noClientErrorDetails
	}
	genericOpenApiError := &globalappconfiguration.GenericOpenAPIError{}
	ok := errors.As(err, &genericOpenApiError)
	if !ok {
		return err.Error()
	}
	msg := genericOpenApiError.Body()
	if msg != nil {
		var msgObj globalappconfiguration.CitrixErrorModel
		unmarshalError := json.Unmarshal(msg, &msgObj)
		if unmarshalError != nil {
			return err.Error()
		}
		return msgObj.GetDetail()
	}

	return err.Error()
}

func ReadQcsClientError(err error) string {
	if err == nil {
		return noClientErrorDetails
	}
	genericOpenApiError := &citrixquickcreate.GenericOpenAPIError{}
	ok := errors.As(err, &genericOpenApiError)
	if !ok {
		return err.Error()
	}
	msg := genericOpenApiError.Body()
	if msg != nil {
		var msgObj citrixquickcreate.ErrorResponse
		unmarshalError := json.Unmarshal(msg, &msgObj)
		if unmarshalError != nil {
			return err.Error()
		}
		if msgObj.Detail.IsSet() {
			return msgObj.GetDetail()
		}
	}

	return err.Error()
}

func ReadCatalogServiceClientError(err error) string {
	if err == nil {
		return noClientErrorDetails
	}
	genericOpenApiError := &citrixquickdeploy.GenericOpenAPIError{}
	ok := errors.As(err, &genericOpenApiError)
	if !ok {
		return err.Error()
	}
	msg := genericOpenApiError.Body()
	if msg != nil {
		var msgObj map[string]string
		unmarshalError := json.Unmarshal(msg, &msgObj)
		if unmarshalError != nil {
			return err.Error()
		}
		return msgObj["message"]
	}

	return err.Error()
}

// <summary>
// Helper function to serialize any struct value into a string
// </summary>
// <param name="model">Input struct value</param>
// <returns>Serialized string value of the struct</returns>
func ConvertToString(model any) (string, error) {
	body, err := json.Marshal(model)
	if err != nil {
		return "", err
	}

	return string(body), nil
}

// <summary>
// Extract Ids from a list of objects
// </summary>
// <param name="slice">Input list of objects</param>
// <returns>List of Ids extracted from input list</returns>
func GetIdsForOrchestrationObjects[objType any](slice []objType) []string {
	val := reflect.ValueOf(slice)
	ids := []string{}

	for i := range val.Len() {
		elem := val.Index(i)
		if elem.Kind() == reflect.Ptr {
			elem = elem.Elem()
		}
		idField := elem.FieldByName("Id")
		if !idField.IsValid() || idField.Kind() != reflect.String {
			continue
		}
		ids = append(ids, idField.String())
	}

	return ids
}

// <summary>
// Filter and Extract Ids from a list of scope responses
// </summary>
// <param name="scopeIdsInState">List of scope Ids in state or config</param>
// <param name="scopeResponses">List of scope objects from remote</param>
// <returns>List of Ids extracted from response</returns>
func GetIdsForFilteredScopeObjects(scopeIdsInState []string, scopeResponses []citrixorchestration.ScopeResponseModel) []string {
	if scopeIdsInState == nil {
		scopeIdsInState = []string{}
	}
	filteredScopes := []citrixorchestration.ScopeResponseModel{}
	for _, scope := range scopeResponses {
		if scope.GetIsTenantScope() && !slices.ContainsFunc(scopeIdsInState, func(scopeId string) bool {
			return strings.EqualFold(scopeId, scope.GetId())
		}) {
			continue
		}
		filteredScopes = append(filteredScopes, scope)
	}
	scopeIds := GetIdsForScopeObjects(filteredScopes)
	return scopeIds
}

// <summary>
// Extract Ids from a list of scope objects
// </summary>
// <param name="slice">Input list of objects</param>
// <returns>List of Ids extracted from input list</returns>
func GetIdsForScopeObjects[objType any](slice []objType) []string {
	ids := GetIdsForOrchestrationObjects(slice)
	filteredIds := []string{}

	for _, id := range ids {
		if id != AllScopeId && id != CtxManagedScopeId {
			filteredIds = append(filteredIds, id)
		}
	}
	return filteredIds
}

// RefreshConfiguredScopes maps an object's remote scopes into state, discarding built-in
// scopes the service assigns automatically so that they do not surface as drift. Scopes the
// configuration listed explicitly are always kept, even if they are built-in.
func RefreshConfiguredScopes(ctx context.Context, diagnostics *diag.Diagnostics, remoteScopes []citrixorchestration.ScopeResponseModel, configuredScopes types.Set) types.Set {
	configuredScopeIds := map[string]bool{}
	for _, scopeId := range StringSetToStringArray(ctx, diagnostics, configuredScopes) {
		configuredScopeIds[strings.ToLower(scopeId)] = true
	}

	keptScopeIds := FilterServiceAssignedScopes(remoteScopes, configuredScopeIds)
	if len(keptScopeIds) == 0 {
		return types.SetNull(types.StringType)
	}

	return StringArrayToStringSet(ctx, diagnostics, keptScopeIds)
}

// FilterServiceAssignedScopes drops the built-in scopes the configuration did not ask for,
// preserving the order of the remaining ones.
func FilterServiceAssignedScopes(scopes []citrixorchestration.ScopeResponseModel, configuredScopeIds map[string]bool) []string {
	keptScopeIds := []string{}
	for _, scope := range scopes {
		scopeId := scope.GetId()
		if scopeId == "" {
			continue
		}

		if configuredScopeIds[strings.ToLower(scopeId)] || !scope.GetIsBuiltIn() {
			keptScopeIds = append(keptScopeIds, scopeId)
		}
	}

	return keptScopeIds
}

// <summary>
// Helper function for generating string validator for an enum value in Terraform schema.
// Only works when all eligible values for the enum type are supported by provider.
// When the eligible values are only partially supported, use custom string validator in schema.
// </summary>
// <param name="enum">Enum from citrix-daas-rest-go package</param>
// <returns>String validator for terraform schema</returns>
func GetValidatorFromEnum[V ~string, T []V](enum T) validator.String {
	var values []string
	for _, i := range enum {
		values = append(values, string(i))
	}
	return stringvalidator.OneOfCaseInsensitive(
		values...,
	)
}

type HttpErrorBody struct {
	ErrorMessage string `json:"errorMessage"`
	Detail       string `json:"detail"`
}

// <summary>
// Wrapper function for reading specific resource from remote with retries
// </summary>
// <param name="request">Request object for the GET call</param>
// <param name="ctx">Context from caller</param>
// <param name="client">Citrix DaaS client from provider context</param>
// <param name="resp">Response from the GET call</param>
// <param name="resourceType">Resource type that would be shown in error message if failed to read resource</param>
// <param name="resourceIdOrName">Resource ID or name that would be shown in error message if failed to read resource</param>
// <returns>Response of the Get call. Raw http response. Error if failed to read the resource.</returns>
func ReadResource[ResponseType any](request any, ctx context.Context, client *citrixdaasclient.CitrixDaasClient, resp *resource.ReadResponse, resourceType, resourceIdOrName string) (ResponseType, *http.Response, error) {
	response, httpResp, err := citrixdaasclient.ExecuteWithRetry[ResponseType](request, client)

	// Resource Location does not return an error if not found
	if resourceType == "Resource Location" {
		if httpResp != nil && httpResp.StatusCode == http.StatusNoContent {
			resp.Diagnostics.AddWarning(
				fmt.Sprintf("%s not found", resourceType),
				fmt.Sprintf("%s %s was not found and will be removed from the state file. An apply action will result in the creation of a new resource.", resourceType, resourceIdOrName),
			)

			resp.State.RemoveResource(ctx)
			// Set err so that control does not go to refresh properties in the read method
			err = fmt.Errorf("could not find resource location %s", resourceIdOrName)
			return response, httpResp, err
		}
	}
	if err != nil && resp != nil {
		httpErrorBody := HttpErrorBody{}
		statusCode := 0
		if httpResp != nil {
			body, _ := io.ReadAll(httpResp.Body)     //nolint:errcheck // Best-effort reading of error response, we are already in an error handler
			_ = json.Unmarshal(body, &httpErrorBody) //nolint:errcheck // Best-effort parsing of error response body, we are already in an error handler
			statusCode = httpResp.StatusCode
		}
		if statusCode == http.StatusNotFound {
			resp.Diagnostics.AddWarning(
				fmt.Sprintf("%s not found", resourceType),
				fmt.Sprintf("%s %s was not found and will be removed from the state file. An apply action will result in the creation of a new resource.", resourceType, resourceIdOrName),
			)

			resp.State.RemoveResource(ctx)
		} else if statusCode == http.StatusInternalServerError && httpErrorBody.Detail == "Object does not exist." {
			resp.Diagnostics.AddWarning(
				fmt.Sprintf("%s not found", resourceType),
				fmt.Sprintf("%s %s was not found and will be removed from the state file. An apply action will result in the creation of a new resource.", resourceType, resourceIdOrName),
			)

			resp.State.RemoveResource(ctx)
		} else if statusCode == http.StatusBadRequest && httpErrorBody.ErrorMessage == "Cannot find this administrator "+resourceIdOrName {
			resp.Diagnostics.AddWarning(
				fmt.Sprintf("%s not found", resourceType),
				fmt.Sprintf("%s %s was not found and will be removed from the state file. An apply action will result in the creation of a new resource.", resourceType, resourceIdOrName),
			)

			resp.State.RemoveResource(ctx)
		} else {
			resp.Diagnostics.AddError(
				fmt.Sprintf("Error Reading %s %s", resourceType, resourceIdOrName),
				"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
					"\nError message: "+ReadClientError(err),
			)
		}
	}

	return response, httpResp, err
}

type JobPollError struct {
	err error
}

func (e *JobPollError) Error() string {
	return e.err.Error()
}

type JobError struct {
	err error
}

func (e *JobError) Error() string {
	return e.err.Error()
}

// <summary>
// Helper function to process async job response. Always add errors to diagnostics
// </summary>
// <param name="ctx">Context from caller</param>
// <param name="client">Citrix DaaS client from provider context</param>
// <param name="jobResp">Job response from async API call</param>
// <param name="errContext">Context of the job to be use as Terraform diagnostic error message title</param>
// <param name="diagnostics">Terraform diagnostics from context</param>
// <param name="maxTimeout">Maximum timeout threashold for job status polling</param>
// <returns>Error if job polling failed or job itself ended in failed state</returns>
func ProcessAsyncJobResponse(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, jobResp *http.Response, errContext string, diagnostics *diag.Diagnostics, maxTimeout int32) error {
	return ProcessAsyncJobResponseWithAddToDiagsOption(ctx, client, jobResp, errContext, diagnostics, maxTimeout, true)
}

// <summary>
// Helper function to process async job response. Takes async job response and polls for result.
// </summary>
// <param name="ctx">Context from caller</param>
// <param name="client">Citrix DaaS client from provider context</param>
// <param name="jobResp">Job response from async API call</param>
// <param name="errContext">Context of the job to be use as Terraform diagnostic error message title</param>
// <param name="diagnostics">Terraform diagnostics from context</param>
// <param name="maxTimeout">Maximum timeout threashold for job status polling</param>
// <param name="addToDiagnostics">Indicates whether error will be added to diagnostics</param>
// <returns>Error if job polling failed or job itself ended in failed state</returns>
func ProcessAsyncJobResponseWithAddToDiagsOption(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, jobResp *http.Response, errContext string, diagnostics *diag.Diagnostics, maxTimeout int32, addToDiagnostics bool) error {
	txId := citrixdaasclient.GetTransactionIdFromHttpResponse(jobResp)

	if jobResp == nil {
		err := errors.New("the request returned no response, so there is no job to poll")
		// Callers that reach here have usually reported the request error already; only add one if they have not.
		if addToDiagnostics && !diagnostics.HasError() {
			diagnostics.AddError(errContext, "TransactionId: "+txId+"\nError message: "+err.Error())
		}
		return &JobPollError{err: err}
	}

	jobId := citrixdaasclient.GetJobIdFromHttpResponse(*jobResp)
	jobResponseModel, err := client.WaitForJob(ctx, jobId, maxTimeout)

	if err != nil {
		if addToDiagnostics {
			errorMessage := jobResponseModel.GetErrorString()
			if errorMessage == "" {
				errorMessage = ReadClientError(err)
			}
			diagnostics.AddError(
				errContext,
				"TransactionId: "+txId+
					"\nJobId: "+jobId+
					"\nError message: "+errorMessage,
			)
		}
		return &JobPollError{err: err}
	}

	if jobResponseModel.GetStatus() != citrixorchestration.JOBSTATUS_COMPLETE {
		errorMessage := "TransactionId: " + txId +
			"\nJobId: " + jobResponseModel.GetId()

		if jobResponseModel.GetStatus() == citrixorchestration.JOBSTATUS_FAILED {
			detailedErrorFound := false
			additionalErrorMessageFound := false
			additionalErrorMessage := ""
			for _, kvp := range jobResponseModel.GetErrorParameters() {
				if kvp.GetName() == "ErrorDetails" {
					errorDetails := kvp.GetValue()
					tflog.Error(ctx, errContext+"\n"+errorMessage+"\nError details: "+errorDetails)

					// Add additional specific error handling for Orchestration job failures here
					if strings.Contains(errorDetails, "No Citrix Workspace Cloud Connector was found") ||
						strings.Contains(errorDetails, "Hcl request is not allowed when connector is in outage mode") {
						detailedErrorFound = true
						errorMessage += "\nError Message: Ensure the Citrix Cloud Connectors in the zone are available and try again."
					}
					if strings.Contains(errorDetails, "Machine profile is not provided and master image has security type as trusted launch") {
						detailedErrorFound = true
						errorMessage += "\nError Message: Master image has security type as trusted launch, this requires machine_profile to be provided."
					}
					if strings.Contains(errorDetails, "The master image associated with this catalog is associated with a VM Generation that is not supported by the configured Service Offering") {
						detailedErrorFound = true
						errorMessage += "\nError Message: service_offering does not support the VM Generation of the master image associated with this catalog."
					}

					prefix := "ErrorMessage :"

					lines := strings.Split(errorDetails, "\n")

					for _, line := range lines {
						trimmedLine := strings.TrimSpace(line)

						// Check if the trimmed line starts with our prefix
						if strings.HasPrefix(trimmedLine, prefix) {
							// Extract the part after the prefix
							errorMsg := strings.TrimSpace(trimmedLine[len(prefix):])
							additionalErrorMessageFound = true
							additionalErrorMessage = errorMsg
						}
					}

					break
				}
			}

			if !detailedErrorFound {
				errorMessage += "\n\nError Message : " + jobResponseModel.GetErrorString()
			}
			if additionalErrorMessageFound {
				errorMessage += "\n\n" + additionalErrorMessage
			}
		}

		if addToDiagnostics {
			diagnostics.AddError(
				errContext,
				errorMessage,
			)
		}

		return &JobError{err: err}
	}

	return nil
}

// <summary>
// Helper function to process async job response. Takes async job response and polls for result.
// </summary>
// <param name="ctx">Context from caller</param>
// <param name="client">Citrix DaaS client from provider context</param>
// <param name="jobResp">Job response from async API call</param>
// <param name="errContext">Context of the job to be use as Terraform diagnostic error message title</param>
// <param name="diagnostics">Terraform diagnostics from context</param>
// <param name="maxTimeout">Maximum timeout threashold for job status polling</param>
// <returns>Error if job polling failed or job itself ended in failed state</returns>
func GetAsyncJobResult[ResponseType any](ctx context.Context, client *citrixdaasclient.CitrixDaasClient, jobResp *http.Response, errContext string, diagnostics *diag.Diagnostics, maxTimeout int32) (ResponseType, error) {
	return GetAsyncJobResultWithAddToDiagsOption[ResponseType](ctx, client, jobResp, errContext, diagnostics, maxTimeout, true)
}

// <summary>
// Helper function to process async job response. Takes async job response and polls for result.
// </summary>
// <param name="ctx">Context from caller</param>
// <param name="client">Citrix DaaS client from provider context</param>
// <param name="jobResp">Job response from async API call</param>
// <param name="errContext">Context of the job to be use as Terraform diagnostic error message title</param>
// <param name="diagnostics">Terraform diagnostics from context</param>
// <param name="maxTimeout">Maximum timeout threashold for job status polling</param>
// <returns>Error if job polling failed or job itself ended in failed state</returns>
func GetAsyncJobResultWithAddToDiagsOption[ResponseType any](ctx context.Context, client *citrixdaasclient.CitrixDaasClient, jobResp *http.Response, errContext string, diagnostics *diag.Diagnostics, maxTimeout int32, addToDiagnostics bool) (ResponseType, error) {
	err := ProcessAsyncJobResponseWithAddToDiagsOption(ctx, client, jobResp, errContext, diagnostics, maxTimeout, addToDiagnostics)

	var response ResponseType
	if err != nil {
		// Job failed. Return nil and error.
		return response, err
	}

	// Job is completed successfully. Get results
	jobId := citrixdaasclient.GetJobIdFromHttpResponse(*jobResp)
	ss := client.ApiClient.JobsAPIsDAAS.JobsGetJobResults(ctx, jobId)
	res, _, err := citrixdaasclient.ExecuteWithRetry[string](ss, client)

	if err == nil {
		err = json.Unmarshal([]byte(res), &response)
		return response, err
	}

	return response, err
}

func WaitForQcsDeploymentTaskWithDiags(ctx context.Context, diagnostics *diag.Diagnostics, client *citrixdaasclient.CitrixDaasClient, maxWaitTimeInSeconds int, taskId string, taskName, deploymentName string, errorContext string) error {
	var taskDiagnostics diag.Diagnostics
	task, httpResp, err := PollQcsTask(ctx, client, &taskDiagnostics, taskId, 10, maxWaitTimeInSeconds)
	diagnostics.Append(taskDiagnostics.Warnings()...)
	for _, taskError := range taskDiagnostics.Errors() {
		diagnostics.AddError(
			fmt.Sprintf("Error %s AWS WorkSpaces Deployment: %s", errorContext, deploymentName),
			taskError.Summary()+"\n"+taskError.Detail(),
		)
	}
	if err != nil {
		return err
	}
	if task.DeploymentTask.GetTaskState() != citrixquickcreate.TASKSTATE_COMPLETED {
		diagnostics.AddError(
			fmt.Sprintf("Error %s AWS WorkSpaces Deployment: %s", errorContext, deploymentName),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				fmt.Sprintf("\nError message: %s was not completed. It has state: %s", taskName, TaskStateEnumToString(task.DeploymentTask.GetTaskState())),
		)
		return err
	}
	return nil
}

// Represents a list item which supports being refreshed from a client model
type RefreshableListItemWithAttributes[clientType any] interface {
	// Gets the key to compare the item with the client model
	GetKey() string

	// Refreshes the item with the client model and returns the updated item
	RefreshListItem(ctx context.Context, diag *diag.Diagnostics, t clientType) ResourceModelWithAttributes

	// Has to implement the ModelWithAttributes interface for conversion back to a Terraform model
	ResourceModelWithAttributes
}

// These functions are used by RefreshListProperties
func GetOrchestrationRebootScheduleKey(r citrixorchestration.RebootScheduleResponseModel) string {
	return r.GetName()
}

func GetOrchestrationDesktopKey(r citrixorchestration.DesktopResponseModel) string {
	return r.GetPublishedName()
}

func GetOrchestrationHypervisorStorageKey(remote citrixorchestration.HypervisorStorageResourceResponseModel) string {
	return remote.GetName()
}

func GetOrchestrationNetworkMappingKey(remote citrixorchestration.NetworkMapResponseModel) string {
	return remote.GetDeviceId()
}

func GetOrchestrationRemotePcOuKey(remote citrixorchestration.RemotePCEnrollmentScopeResponseModel) string {
	return remote.GetOU()
}

func GetOrchestrationSmartAccessTagKey(remote citrixorchestration.SmartAccessTagResponseModel) string {
	return remote.GetFarm() + remote.GetFilter()
}

func GetOrchestrationAccessPolicyKey(remote citrixorchestration.AdvancedAccessPolicyResponseModel) string {
	if remote.GetIsBuiltIn() {
		if remote.GetAllowedConnection() == citrixorchestration.ALLOWEDCONNECTION_VIA_AG {
			return CitrixGatewayConnections
		}

		if remote.GetAllowedConnection() == citrixorchestration.ALLOWEDCONNECTION_NOT_VIA_AG {
			return NonCitrixGatewayConnections
		}
	}

	return remote.GetName()
}

func GetOrchestrationNameValueStringPairKey(remote citrixorchestration.NameValueStringPairModel) string {
	return remote.GetName()
}

func GetSTFGroupMemberKey(remote citrixstorefront.STFGroupMemberResponseModel) string {
	return *remote.GroupName.Get()
}

func GetSTFFarmSetKey(remote citrixstorefront.STFFarmSetResponseModel) string {
	return *remote.Name.Get()
}

func GetSTFRoamingGatewayKey(remote citrixstorefront.STFRoamingGatewayResponseModel) string {
	return *remote.Name.Get()
}

func GetSTFSTAUrlKey(remote citrixstorefront.STFSTAUrlModel) string {
	return *remote.StaUrl.Get()
}

func GetQcsAwsWorkspacesWithMachineIdKey(remote citrixquickcreate.AwsEdcDeploymentMachine) string {
	return remote.GetMachineId()
}

func GetQcsAwsWorkspacesWithUsernameKey(remote citrixquickcreate.AwsEdcDeploymentMachine) string {
	return strings.ToLower(remote.GetUsername())
}

func GetOrchestrationAutoscalePluginKey(remote citrixorchestration.AutoscaleGroupPluginModel) string {
	return strconv.Itoa(int(remote.GetUid()))
}

func GetOrchestrationPowerTimeSchemeKey(remote citrixorchestration.PowerTimeSchemeResponseModel) string {
	return remote.GetDisplayName()
}

func GetOrchestrationPoolSizeScheduleKey(remote citrixorchestration.PoolSizeScheduleResponseModel) string {
	return remote.GetTimeRange()
}

// <summary>
// Helper function for calculating the new state of a list of nested attribute, while
// keeping the order of the elements in the array intact, and adds missing elements
// from remote to state.
// Can be used for refreshing all list nested attributes.
// </summary>
// <param name="state">State values in Terraform model</param>
// <param name="remote">Remote values in client model</param>
// <param name="getClientKey">Function to get the Id from the client model</param>
// <returns>Terraform list for new state</returns>
func RefreshListValueProperties[tfType RefreshableListItemWithAttributes[clientType], clientType any](ctx context.Context, diagnostics *diag.Diagnostics, state types.List, remote []clientType, getClientKey func(clientType) string) types.List {
	unwrappedList := ObjectListToTypedArray[tfType](ctx, diagnostics, state)
	refreshedList := RefreshListProperties[tfType, clientType](ctx, diagnostics, unwrappedList, remote, getClientKey)
	return TypedArrayToObjectList[tfType](ctx, diagnostics, refreshedList)
}

// RefreshListProperties is RefreshListValueProperties for callers that already hold the state as a typed array.
func RefreshListProperties[tfType RefreshableListItemWithAttributes[clientType], clientType any](ctx context.Context, diagnostics *diag.Diagnostics, state []tfType, remote []clientType, getClientKey func(clientType) string) []tfType {
	if len(remote) == 0 {
		return nil
	}

	if state == nil {
		state = []tfType{}
	}

	// Each state item is matched at most once, so duplicate keys pair up in order instead of collapsing onto one item
	stateIndexesByKey := map[string][]int{}
	for index, tfItem := range state {
		key := tfItem.GetKey()
		stateIndexesByKey[key] = append(stateIndexesByKey[key], index)
	}

	newState := state
	keptIndexes := map[int]bool{}
	for _, clientItem := range remote {
		clientKey := getClientKey(clientItem)
		if stateIndexes := stateIndexesByKey[clientKey]; len(stateIndexes) > 0 {
			index := stateIndexes[0]
			stateIndexesByKey[clientKey] = stateIndexes[1:]
			keptIndexes[index] = true

			tfItem := state[index]
			refreshedItem := tfItem.RefreshListItem(ctx, diagnostics, clientItem)
			if typedItem, ok := refreshedItem.(tfType); ok {
				newState[index] = typedItem
			} else {
				diagnostics.AddError("Type assertion failed", "RefreshListItem did not return expected type")
			}
		} else {
			var tfStructItem tfType
			if attributeMap, err := ResourceAttributeMapFromObject(tfStructItem); err == nil {
				// start with the null object to populate all nested lists/objects as null
				tfStructItem = defaultObjectFromObjectValue[tfType](ctx, types.ObjectNull(attributeMap))
				refreshedItem := tfStructItem.RefreshListItem(ctx, diagnostics, clientItem)
				if newStateItem, ok := refreshedItem.(tfType); ok {
					newState = append(newState, newStateItem)
					keptIndexes[len(newState)-1] = true
				} else {
					diagnostics.AddError("Type assertion failed", "RefreshListItem did not return expected type")
				}
			} else {
				diagnostics.AddWarning("Error when creating empty "+reflect.TypeOf(tfStructItem).String(), err.Error())
			}
		}
	}

	result := []tfType{}
	for index, tfItem := range newState {
		if keptIndexes[index] {
			result = append(result, tfItem) // State items not matched by any remote item are removed
		}
	}

	return result
}

// <summary>
// Helper function for calculating the new state of a list of strings, while
// keeping the order of the elements in the array intact, and adds missing elements
// from remote to state.
// Can be used for refreshing all list of strings.
// </summary>
// <param name="state">State values in Terraform model</param>
// <param name="remote">Remote values in client model</param>
// <returns>Array in Terraform model for new state</returns>
func RefreshListValues(ctx context.Context, diagnostics *diag.Diagnostics, state types.List, remote []string) types.List {
	unwrappedList := StringListToStringArray(ctx, diagnostics, state)
	refreshedList := RefreshList(unwrappedList, remote)
	return StringArrayToStringList(ctx, diagnostics, refreshedList)
}

// <summary>
// Helper function for calculating the new state of a list of strings, while
// keeping the order of the elements in the array intact, and adds missing elements
// from remote to state.
// Can be used for refreshing list of strings.
// </summary>
// <param name="state">List of values in state</param>
// <param name="remote">List of values in remote</param>
func RefreshList(state []string, remote []string) []string {
	stateItems := map[string]bool{}
	for _, item := range state {
		stateItems[strings.ToLower(item)] = false // not visited
	}

	for _, item := range remote {
		itemInLowerCase := strings.ToLower(item)
		_, exists := stateItems[itemInLowerCase]
		if !exists {
			state = append(state, item)
		}
		stateItems[itemInLowerCase] = true
	}

	result := []string{}
	for _, item := range state {
		if stateItems[strings.ToLower(item)] {
			result = append(result, item)
		}
	}

	return result
}

// <summary>
// Global panic handler to catch all unexpected errors to prevent provider from crashing.
// Writes crash stack into local txt file for troubleshooting, and displays error message in Terraform Diagnostics.
// </summary>
// <param name="diagnostics">Terraform Diagnostics from context</param>
func PanicHandler(diagnostics *diag.Diagnostics) {
	if r := recover(); r != nil {
		pc, _, _, ok := runtime.Caller(2) // 1=the panic, 2=who called the panic
		f := runtime.FuncForPC(pc)
		if !ok {
			panic(r)
		}
		msg := fmt.Sprintf("An unexpected error occurred in %s.\n\n%v", f.Name(), r)

		// write stack trace to disk so we don't dump on the console
		fileContents := fmt.Sprintf("%s\n\n%s", f.Name(), debug.Stack())
		file, err := os.CreateTemp("", "citrix_provider_crash_stack.*.txt")
		if err == nil {
			defer file.Close() //nolint:errcheck // Error not actionable in defer
			_, err := file.WriteString(fileContents)
			if err == nil {
				msg += "\n\nPlease report this issue to the project maintainers and include this file if present: " + file.Name()
			}
		}

		diagnostics.AddError(
			"Unexpected error in the Citrix provider",
			msg,
		)
	}
}

// <summary>
// Helper function to get the allowed functional level values for setting the minimum functional level for machine catalog and deliver group.
// </summary>
func GetAllowedFunctionalLevelValues(filter string) []string {
	res := []string{}
	filterFound := filter == "" // If no filter is provided, include all values

	// Iterate over the allowed functional level values
	for _, v := range citrixorchestration.AllowedFunctionalLevelEnumValues {
		if v != citrixorchestration.FUNCTIONALLEVEL_UNKNOWN &&
			v != citrixorchestration.FUNCTIONALLEVEL_LMIN &&
			v != citrixorchestration.FUNCTIONALLEVEL_LMAX {
			// If filter is found or no filter is provided, start including values
			if filterFound || string(v) == filter {
				filterFound = true
				res = append(res, string(v))
			}
		}
	}

	return res
}

// <summary>
// Helper function to check the functional level requirement for Catalog.
// </summary>
func CheckFunctionalLevelValues(client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, currentFunctionalLevel string, errorSummary, feature string) bool {
	cleanedFunctionalLevel := strings.Trim(currentFunctionalLevel, "\" ")
	if !slices.Contains(GetAllowedFunctionalLevelValues("L7_20"), cleanedFunctionalLevel) {
		diagnostics.AddError(
			errorSummary,
			fmt.Sprintf("%s is not supported for current catalog functional level %s. Please upgrade your catalog functional level to a supported level.", feature, cleanedFunctionalLevel),
		)
		return false
	}

	return true
}

// <summary>
// Helper function to check the version requirement for DDC.
// </summary>
func CheckProductVersion(client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, requiredCloudOrchestrationApiVersion int32, requiredOnPremOrchestrationApiVersion int32, requiredProductMajorVersion int, requiredProductMinorVersion int, errorSummary string, feature string) bool {
	// Validate DDC version
	if client.AuthConfig.OnPremises {
		productVersionSplit := strings.Split(client.ClientConfig.ProductVersion, ".")
		productMajorVersion, err := strconv.Atoi(productVersionSplit[0])
		if err != nil && diagnostics != nil {
			diagnostics.AddError(
				errorSummary,
				"Error parsing product major version. Error: "+err.Error(),
			)
			return false
		}

		productMinorVersion, err := strconv.Atoi(productVersionSplit[1])
		if err != nil && diagnostics != nil {
			diagnostics.AddError(
				errorSummary,
				"Error parsing product minor version. Error: "+err.Error(),
			)
			return false
		}

		if (productMajorVersion < requiredProductMajorVersion ||
			(productMajorVersion == requiredProductMajorVersion && productMinorVersion < requiredProductMinorVersion)) && diagnostics != nil {
			diagnostics.AddError(
				errorSummary,
				fmt.Sprintf("%s is not supported for current DDC version %d.%d. Please upgrade your DDC product version to %d.%d or above.", feature, productMajorVersion, productMinorVersion, requiredProductMajorVersion, requiredProductMinorVersion),
			)
			return false
		}

		// Validate Orchestration version
		if client.ClientConfig.OrchestrationApiVersion < requiredOnPremOrchestrationApiVersion && diagnostics != nil {
			diagnostics.AddError(
				errorSummary,
				fmt.Sprintf("%s is not supported for current DDC Orchestration Service version %d. Please upgrade your DDC Orchestration Service version to %d or above.", feature, client.ClientConfig.OrchestrationApiVersion, requiredOnPremOrchestrationApiVersion),
			)
			return false
		}
	} else {
		// Validate Orchestration version
		if client.ClientConfig.OrchestrationApiVersion < requiredCloudOrchestrationApiVersion && diagnostics != nil {
			diagnostics.AddError(
				errorSummary,
				fmt.Sprintf("%s is not supported for current DDC Orchestration Service version %d. Please upgrade your DDC Orchestration Service version to %d or above.", feature, client.ClientConfig.OrchestrationApiVersion, requiredCloudOrchestrationApiVersion),
			)
			return false
		}
	}

	return true
}

func GetProductMajorAndMinorVersion(client *citrixdaasclient.CitrixDaasClient) (int, int, error) {
	productVersionSplit := strings.Split(client.ClientConfig.ProductVersion, ".")
	productMajorVersion, err := strconv.Atoi(productVersionSplit[0])
	if err != nil {
		return 0, 0, err
	}

	productMinorVersion, err := strconv.Atoi(productVersionSplit[1])
	if err != nil {
		return 0, 0, err
	}

	return productMajorVersion, productMinorVersion, nil
}

// <summary>
// Helper function to check the version requirement for StoreFront.
// </summary>
func CheckStoreFrontVersion(client *citrixstorefrontclient.STFVersion, ctx context.Context, diagnostic *diag.Diagnostics, requiredMajorVersion int, requiredMinorVersion int) bool {
	// Validate StoreFront version
	versionRequest := client.STFVersionGetVersion(ctx)
	versionResponse, err := versionRequest.Execute()
	if err != nil {
		diagnostic.AddError(
			"Error fetching StoreFront version",
			"Error message: "+err.Error(),
		)
		return false
	}

	if versionResponse.Major.IsSet() && versionResponse.Minor.IsSet() {
		majorVersion := *versionResponse.Major.Get()
		minorVersion := *versionResponse.Minor.Get()

		if majorVersion < requiredMajorVersion ||
			(majorVersion == requiredMajorVersion && minorVersion < requiredMinorVersion) {
			return false
		}
	} else {
		diagnostic.AddError(
			"Error fetching StoreFront version",
			"Error message: StoreFront Major and Minor version not set",
		)
		return false
	}

	return true
}

// </summary>
// Helper function to refresh user list.
// </summary>
func RefreshUsersList(ctx context.Context, diags *diag.Diagnostics, usersSet types.Set, usersInRemote []citrixorchestration.IdentityUserResponseModel) types.Set {
	samNamesMap := map[string]int{}
	upnMap := map[string]int{}
	sidMap := map[string]int{}
	oidMap := map[string]int{}

	for index, userInRemote := range usersInRemote {
		userSamName := userInRemote.GetSamName()
		userPrincipalName := userInRemote.GetPrincipalName()
		userSid := userInRemote.GetSid()
		userOid := userInRemote.GetOid()
		if userSamName != "" {
			samNamesMap[strings.ToLower(userSamName)] = index
		}
		if userPrincipalName != "" {
			upnMap[strings.ToLower(userPrincipalName)] = index
		}
		if userSid != "" {
			sidMap[strings.ToLower(userSid)] = index
		}
		if userOid != "" {
			oidMap[strings.ToLower(userOid)] = index
		}
	}

	res := []string{}
	users := StringSetToStringArray(ctx, diags, usersSet)
	samRegex, _ := regexp.Compile(SamRegex)                //nolint:errcheck // SamRegex is a constant, compile will not fail
	upnRegex, _ := regexp.Compile(UpnRegex)                //nolint:errcheck // UpnRegex is a constant, compile will not fail
	sidRegex, _ := regexp.Compile(ActiveDirectorySidRegex) //nolint:errcheck // ActiveDirectorySidRegex is a constant, compile will not fail
	oidRegex, _ := regexp.Compile(AzureAdOidRegex)         //nolint:errcheck // AzureAdOidRegex is a constant, compile will not fail

	for _, user := range users {
		if samRegex.MatchString(user) {
			index, exists := samNamesMap[strings.ToLower(user)]
			if !exists {
				continue
			}
			res = append(res, user)
			samNamesMap[strings.ToLower(user)] = -1
			if index != -1 {
				userPrincipalName := usersInRemote[index].GetPrincipalName()
				userSid := usersInRemote[index].GetSid()
				_, exists = upnMap[strings.ToLower(userPrincipalName)]
				if exists {
					upnMap[strings.ToLower(userPrincipalName)] = -1
				}
				_, exists = sidMap[strings.ToLower(userSid)]
				if exists {
					sidMap[strings.ToLower(userSid)] = -1
				}
			}

			continue
		}

		if upnRegex.MatchString(user) {
			index, exists := upnMap[strings.ToLower(user)]
			if !exists {
				continue
			}
			res = append(res, user)
			upnMap[strings.ToLower(user)] = -1
			if index != -1 {
				samName := usersInRemote[index].GetSamName()
				userSid := usersInRemote[index].GetSid()
				_, exists = samNamesMap[strings.ToLower(samName)]
				if exists {
					samNamesMap[strings.ToLower(samName)] = -1
				}
				_, exists = sidMap[strings.ToLower(userSid)]
				if exists {
					sidMap[strings.ToLower(userSid)] = -1
				}
			}
		}

		if sidRegex.MatchString(user) {
			index, exists := sidMap[strings.ToLower(user)]
			if !exists {
				continue
			}
			res = append(res, user)
			sidMap[strings.ToLower(user)] = -1
			if index != -1 {
				samName := usersInRemote[index].GetSamName()
				userPrincipalName := usersInRemote[index].GetPrincipalName()
				_, exists = samNamesMap[strings.ToLower(samName)]
				if exists {
					samNamesMap[strings.ToLower(samName)] = -1
				}
				_, exists = upnMap[strings.ToLower(userPrincipalName)]
				if exists {
					upnMap[strings.ToLower(userPrincipalName)] = -1
				}
			}

			continue
		}

		if oidRegex.MatchString(user) {
			index, exists := oidMap[strings.ToLower(user)]
			if !exists {
				continue
			}
			res = append(res, user)
			oidMap[strings.ToLower(user)] = -1
			if index != -1 {
				samName := usersInRemote[index].GetSamName()
				userPrincipalName := usersInRemote[index].GetPrincipalName()
				userSid := usersInRemote[index].GetSid()
				_, exists = samNamesMap[strings.ToLower(samName)]
				if exists {
					samNamesMap[strings.ToLower(samName)] = -1
				}
				_, exists = upnMap[strings.ToLower(userPrincipalName)]
				if exists {
					upnMap[strings.ToLower(userPrincipalName)] = -1
				}
				_, exists = sidMap[strings.ToLower(userSid)]
				if exists {
					sidMap[strings.ToLower(userSid)] = -1
				}
			}
		}
	}

	for samName, index := range samNamesMap {
		if index != -1 { // Users that are only in remote
			res = append(res, samName)
		}
	}

	return StringArrayToStringSet(ctx, diags, res)
}

// <summary>
// Helper function to fetch scope ids from scope names
// </summary>
func FetchScopeIdsByNames(ctx context.Context, diagnostics *diag.Diagnostics, client *citrixdaasclient.CitrixDaasClient, scopeNames []string) ([]string, error) {
	getScopesResponse, httpResp, err := FetchScopes(ctx, client, diagnostics)
	if err != nil {
		return nil, err
	}
	if getScopesResponse == nil {
		err = fmt.Errorf("no admin scopes were returned")
		diagnostics.AddError(
			"Error fetch scope ids from names",
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+err.Error(),
		)
		return nil, err
	}

	scopeNameIdMap := map[string]string{}
	for _, scope := range getScopesResponse {
		scopeNameIdMap[scope.GetName()] = scope.GetId()
	}

	scopeIds := []string{}
	for _, scopeName := range scopeNames {
		scopeIds = append(scopeIds, scopeNameIdMap[scopeName])
	}

	return scopeIds, nil
}

// <summary>
// Helper function to fetch scope names from scope ids
// </summary>
func FetchScopeNamesByIds(ctx context.Context, diagnostics *diag.Diagnostics, client *citrixdaasclient.CitrixDaasClient, scopeIds []string) ([]string, error) {
	getScopesResponse, httpResp, err := FetchScopes(ctx, client, diagnostics)
	if err != nil {
		return nil, err
	}
	if getScopesResponse == nil {
		err = fmt.Errorf("no admin scopes were returned")
		diagnostics.AddError(
			"Error fetch scope names from ids",
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+err.Error(),
		)
		return nil, err
	}

	scopeIdNameMap := map[string]types.String{}
	for _, scope := range getScopesResponse {
		scopeIdNameMap[scope.GetId()] = types.StringValue(scope.GetName())
	}

	scopeNames := []string{}
	for _, scopeId := range scopeIds {
		scopeNames = append(scopeNames, scopeIdNameMap[scopeId].ValueString())
	}

	return scopeNames, nil
}

func FetchScopes(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics) ([]citrixorchestration.ScopeResponseModel, *http.Response, error) {
	getAdminScopesRequest := client.ApiClient.AdminAPIsDAAS.AdminGetAdminScopes(ctx)
	getAdminScopesRequest = getAdminScopesRequest.Limit(250)

	getScopesResponse, httpResp, err := citrixdaasclient.GetAllPagesWithRetry[*citrixorchestration.ScopeResponseModelCollection](getAdminScopesRequest, client)
	if err != nil {
		diagnostics.AddError(
			"Error reading Scopes",
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+ReadClientError(err),
		)
		return []citrixorchestration.ScopeResponseModel{}, httpResp, err
	}
	return getScopesResponse.GetItems(), httpResp, nil
}

func GetUsersUsingIdentity(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, users []string, errorMessage string) ([]citrixorchestration.IdentityUserResponseModel, *http.Response, error) {
	allUsersFromIdentity := []citrixorchestration.IdentityUserResponseModel{}
	var httpResp *http.Response
	var azureAdUsers *citrixorchestration.IdentityUserResponseModelCollection
	var adUsers *citrixorchestration.IdentityUserResponseModelCollection
	var err error

	usersChunks := ChunkSlice(users, 25)
	getIncludedUsersRequest := client.ApiClient.IdentityAPIsDAAS.IdentityGetUsers(ctx).Async(true)

	for _, usersChunk := range usersChunks {
		getIncludedUsersRequest = getIncludedUsersRequest.User(usersChunk).UserType(citrixorchestration.IDENTITYUSERTYPE_ALL)
		//nolint:continuationtoken // each request is bounded to a <=25-user chunk (ChunkSlice above), below the page size; async results are collected via GetAsyncJobResult
		_, httpResp, err = citrixdaasclient.ExecuteWithRetry[*citrixorchestration.IdentityUserResponseModelCollection](getIncludedUsersRequest, client)

		if err != nil {
			diagnostics.AddError(
				errorMessage,
				"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
					"\nError message: "+ReadClientError(err),
			)

			return allUsersFromIdentity, httpResp, err
		}

		adUsers, err = GetAsyncJobResult[*citrixorchestration.IdentityUserResponseModelCollection](ctx, client, httpResp, errorMessage, diagnostics, 5)
		if err != nil {
			return allUsersFromIdentity, httpResp, err
		}

		allUsersFromIdentity = append(allUsersFromIdentity, adUsers.GetItems()...)

		if len(allUsersFromIdentity) < len(usersChunk) {
			getIncludedUsersRequest = getIncludedUsersRequest.User(usersChunk).UserType(citrixorchestration.IDENTITYUSERTYPE_ALL).Provider(citrixorchestration.IDENTITYPROVIDERTYPE_ALL)
			//nolint:continuationtoken // each request is bounded to a <=25-user chunk (ChunkSlice above), below the page size; async results are collected via GetAsyncJobResult
			_, httpResp, err = citrixdaasclient.ExecuteWithRetry[*citrixorchestration.IdentityUserResponseModelCollection](getIncludedUsersRequest, client)

			if err != nil {
				diagnostics.AddError(
					errorMessage,
					"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
						"\nError message: "+ReadClientError(err),
				)
				return allUsersFromIdentity, httpResp, err
			}

			azureAdUsers, err = GetAsyncJobResult[*citrixorchestration.IdentityUserResponseModelCollection](ctx, client, httpResp, errorMessage, diagnostics, 5)
			if err != nil {
				return allUsersFromIdentity, httpResp, err
			}

			allUsersFromIdentity = append(allUsersFromIdentity, azureAdUsers.GetItems()...)
		}
	}

	err = VerifyIdentityUserListCompleteness(users, allUsersFromIdentity)

	if err != nil {
		diagnostics.AddError(
			errorMessage,
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+err.Error(),
		)

		return allUsersFromIdentity, httpResp, err
	}

	return allUsersFromIdentity, httpResp, nil
}

func GetUserIdsUsingIdentity(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, users []string, errorMessage string) ([]string, *http.Response, error) {
	userIds := []string{}
	allUsersFromIdentity, httpResp, err := GetUsersUsingIdentity(ctx, client, diagnostics, users, errorMessage)
	if err != nil {
		return userIds, httpResp, err
	}

	for _, user := range allUsersFromIdentity {
		// Order of priority: UserIdentity, SID, OID
		id := user.GetUserIdentity()
		if id == "" {
			id = user.GetSid()
		}
		if id == "" {
			id = user.GetOid()
		}
		userIds = append(userIds, id)
	}

	return userIds, httpResp, nil
}

func VerifyIdentityUserListCompleteness(inputUserNames []string, remoteUsers []citrixorchestration.IdentityUserResponseModel) error {
	missingUsers := []string{}
	for _, includedUser := range inputUserNames {
		userIndex := slices.IndexFunc(remoteUsers, func(i citrixorchestration.IdentityUserResponseModel) bool {
			return strings.EqualFold(includedUser, i.GetSamName()) || strings.EqualFold(includedUser, i.GetPrincipalName()) || strings.EqualFold(includedUser, i.GetSid()) || strings.EqualFold(includedUser, i.GetOid())
		})
		if userIndex == -1 {
			missingUsers = append(missingUsers, includedUser)
		}
	}

	if len(missingUsers) > 0 {
		return fmt.Errorf("the following users could not be found: %s", strings.Join(missingUsers, ", "))
	}

	return nil
}

func GetConfigValuesForSchema(ctx context.Context, diags *diag.Diagnostics, m ResourceModelWithAttributeMasking) (string, map[string]interface{}) {
	maskedFields := m.GetAttributesNamesToMask()
	sensitiveFields := GetSensitiveFieldsForAttribute(ctx, diags, m.GetAttributes())

	for key, value := range maskedFields {
		sensitiveFields[key] = value
	}
	dataObj := TypedObjectToObjectValue(ctx, diags, m)
	return reflect.TypeOf(m).String(), GetConfigValuesForObject(ctx, diags, dataObj, sensitiveFields)
}

func GetConfigValuesForObject(ctx context.Context, diags *diag.Diagnostics, obj types.Object, sensitiveFields map[string]bool) map[string]interface{} {
	// Get the attributes for the object
	attributes := obj.Attributes()
	configValues := make(map[string]interface{})
	for name, attribute := range attributes {
		if _, ok := sensitiveFields[name]; ok {
			configValues[name] = SensitiveFieldMaskedValue
			continue
		}

		configValues[name] = getAttributeValues(ctx, diags, attribute, sensitiveFields)
	}
	return configValues
}

func GetConfigValuesForMap(ctx context.Context, diags *diag.Diagnostics, configMap types.Map) map[string]interface{} {
	if configMap.IsNull() || configMap.IsUnknown() {
		return nil
	}
	configValues := make(map[string]interface{})
	for name, value := range configMap.Elements() {
		configValues[name] = getAttributeValues(ctx, diags, value, map[string]bool{})
	}
	return configValues
}

func getAttributeValues(ctx context.Context, diags *diag.Diagnostics, attribute attr.Value, sensitiveFields map[string]bool) interface{} {
	refVal := reflect.ValueOf(attribute)
	switch attribute.(type) {
	case types.String:
		if strVal, ok := refVal.Interface().(types.String); ok {
			return strVal.ValueString()
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.String")
		return ""
	case types.Bool:
		if boolVal, ok := refVal.Interface().(types.Bool); ok {
			return boolVal.ValueBool()
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.Bool")
		return false
	case types.Int64:
		if intVal, ok := refVal.Interface().(types.Int64); ok {
			return intVal.ValueInt64()
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.Int64")
		return 0
	case types.Int32:
		if intVal, ok := refVal.Interface().(types.Int32); ok {
			return intVal.ValueInt32()
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.Int32")
		return 0
	case types.Float64:
		if floatVal, ok := refVal.Interface().(types.Float64); ok {
			return floatVal.ValueFloat64()
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.Float64")
		return 0.0
	case types.Float32:
		if floatVal, ok := refVal.Interface().(types.Float32); ok {
			return floatVal.ValueFloat32()
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.Float32")
		return 0.0
	case types.List:
		reflectedList, ok := refVal.Interface().(types.List)

		if !ok {
			diags.AddError("Type assertion failed", "Failed to convert to types.List")

			return nil
		}
		reflectedElementType := reflect.TypeOf(reflectedList.ElementType(ctx))
		if reflectedElementType.String() == "basetypes.StringType" {
			return StringListToStringArray(ctx, diags, reflectedList)
		} else if reflectedElementType.String() == "basetypes.ObjectType" {
			objectList := make([]map[string]interface{}, 0)
			for _, item := range reflectedList.Elements() {
				if objVal, ok := item.(types.Object); ok {
					objectList = append(objectList, GetConfigValuesForObject(ctx, diags, objVal, sensitiveFields))
				} else {
					diags.AddError("Type assertion failed", "Failed to convert list item to types.Object")
				}
			}
			return objectList
		} else {
			diags.AddWarning("Invalid Element Type", "Following element type is not supported in lists: "+reflectedElementType.String())
			return nil
		}
	case types.Set:
		reflectedSet, ok := refVal.Interface().(types.Set)
		if !ok {
			diags.AddError("Type assertion failed", "Failed to convert to types.Set")
			return nil
		}
		reflectedElementType := reflect.TypeOf(reflectedSet.ElementType(ctx))
		if reflectedElementType.String() == "basetypes.StringType" {
			return StringSetToStringArray(ctx, diags, reflectedSet)
		} else if reflectedElementType.String() == "basetypes.ObjectType" {
			objectList := make([]map[string]interface{}, 0)
			for _, item := range reflectedSet.Elements() {
				if objVal, ok := item.(types.Object); ok {
					objectList = append(objectList, GetConfigValuesForObject(ctx, diags, objVal, sensitiveFields))
				} else {
					diags.AddError("Type assertion failed", "Failed to convert list item to types.Object")
				}
			}
			return objectList
		} else {
			diags.AddWarning("Invalid Element Type", "Following element type is not supported in sets: "+reflectedElementType.String())
			return nil
		}
	case types.Map: // Revisit this once schema uses Maps
		reflectedMap, ok := refVal.Interface().(types.Map)
		if !ok {
			diags.AddError("Type assertion failed", "Failed to convert to types.Map")
			return nil
		}
		reflectedValueType := reflect.TypeOf(reflectedMap.ElementType(ctx))
		if reflectedValueType.String() == "basetypes.StringType" || reflectedValueType.String() == "basetypes.Int64Type" || reflectedValueType.String() == "basetypes.Float64Type" || reflectedValueType.String() == "basetypes.BoolType" {
			return GetConfigValuesForMap(ctx, diags, reflectedMap)
		} else if reflectedValueType.String() == "basetypes.ObjectType" {
			objectList := make(map[string]interface{})
			for key, item := range reflectedMap.Elements() {
				if objVal, ok := item.(types.Object); ok {
					objectList[key] = GetConfigValuesForObject(ctx, diags, objVal, sensitiveFields)
				} else {
					diags.AddError("Type assertion failed", "Failed to convert map item to types.Object")
				}
			}
			return objectList
		} else {
			diags.AddWarning("Invalid Element Type", "Following element type is not supported in maps: "+reflectedValueType.String())
			return nil
		}

	case types.Object:
		if objVal, ok := refVal.Interface().(types.Object); ok {
			return GetConfigValuesForObject(ctx, diags, objVal, sensitiveFields)
		}
		diags.AddError("Type assertion failed", "Failed to convert to types.Object")
		return nil
	default:
		// Unknown type
		diags.AddWarning("Invalid Attribute Type", "Attribute type not supported: "+reflect.TypeOf(attribute).String())
		return nil
	}
}

func GetSensitiveFieldsForAttribute(ctx context.Context, diags *diag.Diagnostics, attributes map[string]schema.Attribute) map[string]bool {
	sensitiveFields := map[string]bool{}
	for name, attribute := range attributes {
		fieldsMap, isSensitive := CheckIfFieldIsSensitive(ctx, diags, attribute)
		if isSensitive {
			if fieldsMap != nil {
				for key, val := range fieldsMap {
					sensitiveFields[key] = val
				}
			} else {
				sensitiveFields[name] = true
			}
		}
	}
	return sensitiveFields
}

func CheckIfFieldIsSensitive(ctx context.Context, diags *diag.Diagnostics, attribute schema.Attribute) (map[string]bool, bool) {
	// If root attribute is sensitive, return true.
	if attribute.IsSensitive() {
		return nil, true
	}

	switch attr := attribute.(type) {
	case schema.StringAttribute, schema.BoolAttribute, schema.Int64Attribute, schema.Int32Attribute, schema.Float64Attribute, schema.Float32Attribute, schema.ListAttribute, schema.SetAttribute, schema.MapAttribute:
		return nil, false
	case schema.SingleNestedAttribute:
		sensitiveFields := GetSensitiveFieldsForAttribute(ctx, diags, attr.Attributes)
		return sensitiveFields, len(sensitiveFields) > 0
	case schema.ListNestedAttribute:
		sensitiveFields := GetSensitiveFieldsForAttribute(ctx, diags, attr.NestedObject.Attributes)
		return sensitiveFields, len(sensitiveFields) > 0
	case schema.SetNestedAttribute:
		sensitiveFields := GetSensitiveFieldsForAttribute(ctx, diags, attr.NestedObject.Attributes)
		return sensitiveFields, len(sensitiveFields) > 0
	case schema.MapNestedAttribute: // Revisit this once schema uses MapNestedAttribute
		sensitiveFields := GetSensitiveFieldsForAttribute(ctx, diags, attr.NestedObject.Attributes)
		return sensitiveFields, len(sensitiveFields) > 0
	}
	diags.AddWarning("Invalid Attribute Type", "Attribute type not supported: "+reflect.TypeOf(attribute).String())
	return nil, false
}

// <summary>
// Helper function to poll the task until either the task completed or error out or timed out.
// </summary>
func PollQcsTask(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, taskId string, pollIntervalSeconds int, maxWaitTimeSeconds int) (*citrixquickcreate.GetTaskAsync200Response, *http.Response, error) {
	if pollIntervalSeconds == 0 {
		// Default to 10 seconds
		pollIntervalSeconds = 10
	}
	if maxWaitTimeSeconds == 0 {
		// Default to 5 minutes
		maxWaitTimeSeconds = 300
	}

	startTime := time.Now()
	getTaskRequest := client.QuickCreateClient.TasksQCS.GetTaskAsync(ctx, client.ClientConfig.CustomerId, taskId)

	var taskResponse *citrixquickcreate.GetTaskAsync200Response
	var httpResp *http.Response
	var err error

	for time.Since(startTime) <= time.Second*time.Duration(maxWaitTimeSeconds) {
		taskResponse, httpResp, err = citrixdaasclient.ExecuteWithRetry[*citrixquickcreate.GetTaskAsync200Response](getTaskRequest, client)
		if err != nil {
			diagnostics.AddError(
				"Error polling task: "+taskId,
				"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
					"\nError message: "+ReadQcsClientError(err),
			)
			return nil, httpResp, err
		} else if failedTask := failedQcsTask(taskResponse); failedTask != nil {
			err = qcsTaskError(taskId, failedTask)
			transactionId := failedTask.GetTransactionId()
			if transactionId == "" {
				transactionId = citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)
			}
			diagnostics.AddError(
				"Task failed: "+taskId,
				"TransactionId: "+transactionId+
					"\nError message: "+err.Error(),
			)
			return nil, httpResp, err
		} else if taskResponse != nil &&
			((taskResponse.ResourceConnectionTask != nil && taskResponse.ResourceConnectionTask.GetTaskState() == citrixquickcreate.TASKSTATE_COMPLETED) ||
				(taskResponse.DeploymentTask != nil && taskResponse.DeploymentTask.GetTaskState() == citrixquickcreate.TASKSTATE_COMPLETED)) {
			return taskResponse, httpResp, nil
		}

		time.Sleep(time.Second * time.Duration(pollIntervalSeconds))
		continue
	}

	err = fmt.Errorf("task %s did not finish within %d seconds", taskId, maxWaitTimeSeconds)
	diagnostics.AddError(
		"Error polling task: "+taskId,
		"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
			"\nError message: "+err.Error(),
	)
	return nil, httpResp, err
}

// failedQcsTask returns the resource connection or deployment task in the response if it ended in the ERROR state.
func failedQcsTask(taskResponse *citrixquickcreate.GetTaskAsync200Response) *citrixquickcreate.TaskBase {
	if taskResponse == nil {
		return nil
	}
	if task := taskResponse.ResourceConnectionTask; task != nil && task.GetTaskState() == citrixquickcreate.TASKSTATE_ERROR {
		return &task.TaskBase
	}
	if task := taskResponse.DeploymentTask; task != nil && task.GetTaskState() == citrixquickcreate.TASKSTATE_ERROR {
		return &task.TaskBase
	}
	return nil
}

// qcsTaskError describes a failed task with the status and error messages the service reported for it.
func qcsTaskError(taskId string, task *citrixquickcreate.TaskBase) error {
	details := []string{}
	if status := task.GetStatus(); status != "" {
		details = append(details, status)
	}
	for _, taskError := range task.GetErrors() {
		if message := taskError.GetMessage(); message != "" {
			details = append(details, message)
		}
	}
	if len(details) == 0 {
		return fmt.Errorf("task %s ended in state %s", taskId, citrixquickcreate.TASKSTATE_ERROR)
	}
	return fmt.Errorf("task %s ended in state %s: %s", taskId, citrixquickcreate.TASKSTATE_ERROR, strings.Join(details, "; "))
}

func GetCCAdminAccessPolicyKey(r ccadmins.AdministratorAccessPolicyModel) string {
	return CCAdminAccessPolicyKey(r.GetDisplayName(), r.GetServiceName())
}

// CCAdminAccessPolicyKey includes the service because the same policy name can exist under multiple services.
func CCAdminAccessPolicyKey(name string, serviceName string) string {
	return name + "|" + strings.ToLower(serviceName)
}

func RefreshTenantSet(ctx context.Context, diagnostics *diag.Diagnostics, tenants []citrixorchestration.RefResponseModel) types.Set {
	var remoteTenants []string
	for _, tenant := range tenants {
		remoteTenants = append(remoteTenants, tenant.GetId())
	}
	return StringArrayToStringSet(ctx, diagnostics, remoteTenants)
}

func ConstructTagsRequestModel(ctx context.Context, diagnostics *diag.Diagnostics, tagSet types.Set) citrixorchestration.TagsRequestModel {
	tags := []string{}
	if !tagSet.IsNull() {
		tags = StringSetToStringArray(ctx, diagnostics, tagSet)
	}
	var setTagsRequestBody citrixorchestration.TagsRequestModel
	setTagsRequestBody.SetItems(tags)
	return setTagsRequestBody
}

func RefreshTagSet(ctx context.Context, diagnostics *diag.Diagnostics, tags []string) types.Set {
	if len(tags) > 0 {
		return StringArrayToStringSet(ctx, diagnostics, tags)
	} else {
		return types.SetNull(types.StringType)
	}
}

func ProcessTagsResponseCollection(diagnostics *diag.Diagnostics, tagsResp *citrixorchestration.TagResponseModelCollection, httpResp *http.Response, err error, resourceType string, resourceId string) []string {
	tags := []string{}
	if err != nil {
		diagnostics.AddError(
			fmt.Sprintf("Error get tags for %s %s", resourceType, resourceId),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+ReadClientError(err),
		)
		// Continue without return in order to get other attributes refreshed in state
		return tags
	}
	if tagsResp == nil || len(tagsResp.GetItems()) == 0 {
		return tags
	}
	for _, tag := range tagsResp.GetItems() {
		tags = append(tags, tag.GetId())
	}
	return tags
}

func GetMachineAdAccountKey(r citrixorchestration.ProvisioningSchemeMachineAccountResponseModel) string {
	return strings.ToLower(r.GetSamName())
}

func GetAssignMachineToUserKey(r citrixorchestration.MachineResponseModel) string {
	return strings.ToLower(r.GetName())
}

// PollZoneForResourceLocation waits for Citrix Cloud to sync the zone of a resource location.
// Zones are matched by resource location id because a zone left from a deleted resource location can still have the same name.
func PollZoneForResourceLocation(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, resourceLocationId string) (*citrixorchestration.ZoneDetailResponseModel, *http.Response, error) {
	// default polling to every 10 seconds
	pollInterval := 10
	startTime := time.Now()

	for time.Since(startTime) <= time.Minute*time.Duration(8) {
		// Zone sync should be completed within 8 minutes

		getZonesRequest := client.ApiClient.ZonesAPIsDAAS.ZonesGetZones(ctx)
		zones, httpResp, err := citrixdaasclient.GetAllPagesWithRetry[*citrixorchestration.ZoneResponseModelCollection](getZonesRequest, client)
		if err != nil {
			return nil, httpResp, err
		}

		zoneId := GetZoneIdForResourceLocation(zones.GetItems(), resourceLocationId)
		if zoneId != "" {
			getZoneRequest := client.ApiClient.ZonesAPIsDAAS.ZonesGetZone(ctx, zoneId)
			return citrixdaasclient.ExecuteWithRetry[*citrixorchestration.ZoneDetailResponseModel](getZoneRequest, client)
		}

		time.Sleep(time.Second * time.Duration(pollInterval))
	}

	// No request failed, so there is no transaction to report
	return nil, nil, fmt.Errorf("timed out waiting for the zone of resource location %s", resourceLocationId)
}

// GetZoneIdForResourceLocation returns the id of the zone synced from the resource location, or an empty string if there is none.
func GetZoneIdForResourceLocation(zones []citrixorchestration.ZoneResponseModel, resourceLocationId string) string {
	for _, zone := range zones {
		resourceLocation := zone.GetResourceLocation()
		if strings.EqualFold(resourceLocation.GetId(), resourceLocationId) {
			return zone.GetId()
		}
	}
	return ""
}

// ChunkSlice divides a slice into chunks of a given size.
func ChunkSlice[T any](s []T, chunkSize int) [][]T {
	if chunkSize <= 0 {
		return nil
	}

	var chunks [][]T
	for i := 0; i < len(s); i += chunkSize {
		end := i + chunkSize
		if end > len(s) {
			end = len(s)
		}
		chunks = append(chunks, s[i:end])
	}
	return chunks
}

var AllowedTimeZoneValues = []string{
	"Afghanistan Standard Time",
	"FLE Standard Time",
	"Central Europe Standard Time",
	"W. Central Africa Standard Time",
	"UTC-11",
	"W. Europe Standard Time",
	"SA Western Standard Time",
	"Pacific SA Standard Time",
	"Argentina Standard Time",
	"Caucasus Standard Time",
	"AUS Eastern Standard Time",
	"Azerbaijan Standard Time",
	"Eastern Standard Time",
	"Arab Standard Time",
	"Bangladesh Standard Time",
	"Belarus Standard Time",
	"Romance Standard Time",
	"Central America Standard Time",
	"Atlantic Standard Time",
	"Venezuela Standard Time",
	"Central European Standard Time",
	"South Africa Standard Time",
	"UTC",
	"E. South America Standard Time",
	"Central Asia Standard Time",
	"Singapore Standard Time",
	"Greenwich Standard Time",
	"Cape Verde Standard Time",
	"SE Asia Standard Time",
	"SA Pacific Standard Time",
	"China Standard Time",
	"Myanmar Standard Time",
	"E. Africa Standard Time",
	"Hawaiian Standard Time",
	"E. Europe Standard Time",
	"Tokyo Standard Time",
	"Egypt Standard Time",
	"SA Eastern Standard Time",
	"GMT Standard Time",
	"Fiji Standard Time",
	"West Asia Standard Time",
	"Georgian Standard Time",
	"GTB Standard Time",
	"Greenland Standard Time",
	"West Pacific Standard Time",
	"Mauritius Standard Time",
	"India Standard Time",
	"Iran Standard Time",
	"Arabic Standard Time",
	"Israel Standard Time",
	"Jordan Standard Time",
	"UTC+12",
	"Korea Standard Time",
	"Middle East Standard Time",
	"Central Standard Time",
	"Ulaanbaatar Standard Time",
	"Morocco Standard Time",
	"Namibia Standard Time",
	"Nepal Standard Time",
	"Central Pacific Standard Time",
	"New Zealand Standard Time",
	"Pakistan Standard Time",
	"Paraguay Standard Time",
	"Pacific Standard Time",
	"Russian Standard Time",
	"Samoa Standard Time",
	"UTC-02",
	"Sri Lanka Standard Time",
	"Syria Standard Time",
	"Taipei Standard Time",
	"Tonga Standard Time",
	"Türkiye Standard Time",
	"Arabian Standard Time",
	"Mountain Standard Time",
	"Montevideo Standard Time",
}
