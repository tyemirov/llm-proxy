// Generated from OpenAPI by sdk/swift/generate-models.mjs. Do not edit.
import Foundation

public enum ApplicationErrorSource: String, Codable, Sendable, Equatable {
    case `application` = "application"
}

public enum ApplicationErrorCode: String, Codable, Sendable, Equatable {
    case `applicationAuthenticationRequired` = "application_authentication_required"
    case `applicationBindingUnavailable` = "application_binding_unavailable"
    case `applicationOperationDenied` = "application_operation_denied"
    case `applicationRequestConflict` = "application_request_conflict"
    case `applicationRequestNotFound` = "application_request_not_found"
    case `applicationRequestUncertain` = "application_request_uncertain"
    case `applicationResourceNotFound` = "application_resource_not_found"
    case `invalidIdempotencyKey` = "invalid_idempotency_key"
    case `invalidRequest` = "invalid_request"
    case `invalidResponse` = "invalid_response"
}

public struct ApplicationError: Codable, Sendable, Equatable {
    public var `source`: ApplicationErrorSource
    public var `code`: ApplicationErrorCode
    public var `message`: String
    public var `requestId`: String
    public init(`source`: ApplicationErrorSource, `code`: ApplicationErrorCode, `message`: String, `requestId`: String) {
        self.`source` = `source`
        self.`code` = `code`
        self.`message` = `message`
        self.`requestId` = `requestId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`source` = try container.decode(ApplicationErrorSource.self, forKey: WireKey("source"))
        self.`code` = try container.decode(ApplicationErrorCode.self, forKey: WireKey("code"))
        self.`message` = try container.decode(String.self, forKey: WireKey("message"))
        self.`requestId` = try container.decode(String.self, forKey: WireKey("request_id"))
        let known = Set(["source","code","message","request_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ApplicationError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`source`, forKey: WireKey("source"))
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encode(`message`, forKey: WireKey("message"))
        try container.encode(`requestId`, forKey: WireKey("request_id"))
    }
}

public struct ApplicationErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: ApplicationError
    public init(`error`: ApplicationError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(ApplicationError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ApplicationErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public struct ApplicationFinancialRequestQuote: Codable, Sendable, Equatable {
    public var `id`: String
    public var `processingDigest`: String
    public init(`id`: String, `processingDigest`: String) {
        self.`id` = `id`
        self.`processingDigest` = `processingDigest`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`processingDigest` = try container.decode(String.self, forKey: WireKey("processing_digest"))
        let known = Set(["id","processing_digest"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ApplicationFinancialRequestQuote: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`processingDigest`, forKey: WireKey("processing_digest"))
    }
}

public enum ApplicationFinancialRequestExecutionKind: String, Codable, Sendable, Equatable {
    case `textRequest` = "text_request"
    case `mediaOperation` = "media_operation"
    case `dictationRequest` = "dictation_request"
}

public enum ApplicationFinancialRequestCurrency: String, Codable, Sendable, Equatable {
    case `uSD` = "USD"
}

public enum ApplicationFinancialRequestReservationState: String, Codable, Sendable, Equatable {
    case `held` = "held"
    case `settled` = "settled"
    case `released` = "released"
    case `reconciliationRequired` = "reconciliation_required"
}

public enum ApplicationFinancialRequestExecutionState: String, Codable, Sendable, Equatable {
    case `accepted` = "accepted"
    case `executing` = "executing"
    case `completed` = "completed"
    case `failed` = "failed"
    case `uncertain` = "uncertain"
    case `quoteReserved` = "quote_reserved"
}

public enum ApplicationFinancialRequestState: String, Codable, Sendable, Equatable {
    case `pending` = "pending"
    case `uncertain` = "uncertain"
    case `settled` = "settled"
    case `definitelyUndispatchedReleased` = "definitely_undispatched_released"
}

public struct ApplicationFinancialRequestReceiptExactCustomerCharge: Codable, Sendable, Equatable {
    public var `numerator`: String
    public var `denominator`: String
    public init(`numerator`: String, `denominator`: String) {
        self.`numerator` = `numerator`
        self.`denominator` = `denominator`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`numerator` = try container.decode(String.self, forKey: WireKey("numerator"))
        self.`denominator` = try container.decode(String.self, forKey: WireKey("denominator"))
        let known = Set(["numerator","denominator"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ApplicationFinancialRequestReceiptExactCustomerCharge: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`numerator`, forKey: WireKey("numerator"))
        try container.encode(`denominator`, forKey: WireKey("denominator"))
    }
}

public struct ApplicationFinancialRequestReceipt: Codable, Sendable, Equatable {
    public var `id`: String
    public var `revision`: Int64
    public var `exactCustomerCharge`: ApplicationFinancialRequestReceiptExactCustomerCharge
    public var `postedCents`: String
    public var `settledAt`: String
    public init(`id`: String, `revision`: Int64, `exactCustomerCharge`: ApplicationFinancialRequestReceiptExactCustomerCharge, `postedCents`: String, `settledAt`: String) {
        self.`id` = `id`
        self.`revision` = `revision`
        self.`exactCustomerCharge` = `exactCustomerCharge`
        self.`postedCents` = `postedCents`
        self.`settledAt` = `settledAt`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`revision` = try container.decode(Int64.self, forKey: WireKey("revision"))
        self.`exactCustomerCharge` = try container.decode(ApplicationFinancialRequestReceiptExactCustomerCharge.self, forKey: WireKey("exact_customer_charge"))
        self.`postedCents` = try container.decode(String.self, forKey: WireKey("posted_cents"))
        self.`settledAt` = try container.decode(String.self, forKey: WireKey("settled_at"))
        let known = Set(["id","revision","exact_customer_charge","posted_cents","settled_at"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ApplicationFinancialRequestReceipt: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`revision`, forKey: WireKey("revision"))
        try container.encode(`exactCustomerCharge`, forKey: WireKey("exact_customer_charge"))
        try container.encode(`postedCents`, forKey: WireKey("posted_cents"))
        try container.encode(`settledAt`, forKey: WireKey("settled_at"))
    }
}

public struct ApplicationFinancialRequest: Codable, Sendable, Equatable {
    public var `quote`: Presence<ApplicationFinancialRequestQuote>
    public var `requestId`: String
    public var `reservationId`: String
    public var `executionId`: String
    public var `executionKind`: ApplicationFinancialRequestExecutionKind
    public var `requestDigest`: String
    public var `pricingRevision`: String
    public var `priceSnapshotDigest`: String
    public var `currency`: ApplicationFinancialRequestCurrency
    public var `maximumCents`: String
    public var `reservationState`: ApplicationFinancialRequestReservationState
    public var `reservationRevision`: Int64
    public var `executionState`: ApplicationFinancialRequestExecutionState
    public var `state`: ApplicationFinancialRequestState
    public var `updatedAt`: String
    public var `receipt`: Nullable<ApplicationFinancialRequestReceipt>
    public init(`requestId`: String, `reservationId`: String, `executionId`: String, `executionKind`: ApplicationFinancialRequestExecutionKind, `requestDigest`: String, `pricingRevision`: String, `priceSnapshotDigest`: String, `currency`: ApplicationFinancialRequestCurrency, `maximumCents`: String, `reservationState`: ApplicationFinancialRequestReservationState, `reservationRevision`: Int64, `executionState`: ApplicationFinancialRequestExecutionState, `state`: ApplicationFinancialRequestState, `updatedAt`: String, `receipt`: Nullable<ApplicationFinancialRequestReceipt>, `quote`: Presence<ApplicationFinancialRequestQuote> = .omitted) {
        self.`quote` = `quote`
        self.`requestId` = `requestId`
        self.`reservationId` = `reservationId`
        self.`executionId` = `executionId`
        self.`executionKind` = `executionKind`
        self.`requestDigest` = `requestDigest`
        self.`pricingRevision` = `pricingRevision`
        self.`priceSnapshotDigest` = `priceSnapshotDigest`
        self.`currency` = `currency`
        self.`maximumCents` = `maximumCents`
        self.`reservationState` = `reservationState`
        self.`reservationRevision` = `reservationRevision`
        self.`executionState` = `executionState`
        self.`state` = `state`
        self.`updatedAt` = `updatedAt`
        self.`receipt` = `receipt`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`quote` = try container.presence(ApplicationFinancialRequestQuote.self, "quote", nullable: false)
        self.`requestId` = try container.decode(String.self, forKey: WireKey("request_id"))
        self.`reservationId` = try container.decode(String.self, forKey: WireKey("reservation_id"))
        self.`executionId` = try container.decode(String.self, forKey: WireKey("execution_id"))
        self.`executionKind` = try container.decode(ApplicationFinancialRequestExecutionKind.self, forKey: WireKey("execution_kind"))
        self.`requestDigest` = try container.decode(String.self, forKey: WireKey("request_digest"))
        self.`pricingRevision` = try container.decode(String.self, forKey: WireKey("pricing_revision"))
        self.`priceSnapshotDigest` = try container.decode(String.self, forKey: WireKey("price_snapshot_digest"))
        self.`currency` = try container.decode(ApplicationFinancialRequestCurrency.self, forKey: WireKey("currency"))
        self.`maximumCents` = try container.decode(String.self, forKey: WireKey("maximum_cents"))
        self.`reservationState` = try container.decode(ApplicationFinancialRequestReservationState.self, forKey: WireKey("reservation_state"))
        self.`reservationRevision` = try container.decode(Int64.self, forKey: WireKey("reservation_revision"))
        self.`executionState` = try container.decode(ApplicationFinancialRequestExecutionState.self, forKey: WireKey("execution_state"))
        self.`state` = try container.decode(ApplicationFinancialRequestState.self, forKey: WireKey("state"))
        self.`updatedAt` = try container.decode(String.self, forKey: WireKey("updated_at"))
        self.`receipt` = try container.decode(Nullable<ApplicationFinancialRequestReceipt>.self, forKey: WireKey("receipt"))
        let known = Set(["quote","request_id","reservation_id","execution_id","execution_kind","request_digest","pricing_revision","price_snapshot_digest","currency","maximum_cents","reservation_state","reservation_revision","execution_state","state","updated_at","receipt"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ApplicationFinancialRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`quote`, "quote", nullable: false)
        try container.encode(`requestId`, forKey: WireKey("request_id"))
        try container.encode(`reservationId`, forKey: WireKey("reservation_id"))
        try container.encode(`executionId`, forKey: WireKey("execution_id"))
        try container.encode(`executionKind`, forKey: WireKey("execution_kind"))
        try container.encode(`requestDigest`, forKey: WireKey("request_digest"))
        try container.encode(`pricingRevision`, forKey: WireKey("pricing_revision"))
        try container.encode(`priceSnapshotDigest`, forKey: WireKey("price_snapshot_digest"))
        try container.encode(`currency`, forKey: WireKey("currency"))
        try container.encode(`maximumCents`, forKey: WireKey("maximum_cents"))
        try container.encode(`reservationState`, forKey: WireKey("reservation_state"))
        try container.encode(`reservationRevision`, forKey: WireKey("reservation_revision"))
        try container.encode(`executionState`, forKey: WireKey("execution_state"))
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`updatedAt`, forKey: WireKey("updated_at"))
        try container.encode(`receipt`, forKey: WireKey("receipt"))
    }
}

public enum AspectRatioImageGenerationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `imageGenerate` = "image.generate"
}

public struct AspectRatioImageGenerationOperationRequestInput: Codable, Sendable, Equatable {
    public var `prompt`: String
    public init(`prompt`: String) {
        self.`prompt` = `prompt`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`prompt` = try container.decode(String.self, forKey: WireKey("prompt"))
        let known = Set(["prompt"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AspectRatioImageGenerationOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`prompt`, forKey: WireKey("prompt"))
    }
}

public enum AspectRatioImageGenerationOperationRequestControlsOutputFormat: String, Codable, Sendable, Equatable {
    case `png` = "png"
    case `jpeg` = "jpeg"
    case `webp` = "webp"
}

public struct AspectRatioImageGenerationOperationRequestControls: Codable, Sendable, Equatable {
    public var `aspectRatio`: String
    public var `outputFormat`: AspectRatioImageGenerationOperationRequestControlsOutputFormat
    public var `outputCount`: Int64
    public init(`aspectRatio`: String, `outputFormat`: AspectRatioImageGenerationOperationRequestControlsOutputFormat, `outputCount`: Int64) {
        self.`aspectRatio` = `aspectRatio`
        self.`outputFormat` = `outputFormat`
        self.`outputCount` = `outputCount`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`aspectRatio` = try container.decode(String.self, forKey: WireKey("aspect_ratio"))
        self.`outputFormat` = try container.decode(AspectRatioImageGenerationOperationRequestControlsOutputFormat.self, forKey: WireKey("output_format"))
        self.`outputCount` = try container.decode(Int64.self, forKey: WireKey("output_count"))
        let known = Set(["aspect_ratio","output_format","output_count"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AspectRatioImageGenerationOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`aspectRatio`, forKey: WireKey("aspect_ratio"))
        try container.encode(`outputFormat`, forKey: WireKey("output_format"))
        try container.encode(`outputCount`, forKey: WireKey("output_count"))
    }
}

public struct AspectRatioImageGenerationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: AspectRatioImageGenerationOperationRequestCapability
    public var `input`: AspectRatioImageGenerationOperationRequestInput
    public var `controls`: AspectRatioImageGenerationOperationRequestControls
    public var `provider`: String
    public var `model`: String
    public init(`capability`: AspectRatioImageGenerationOperationRequestCapability, `input`: AspectRatioImageGenerationOperationRequestInput, `controls`: AspectRatioImageGenerationOperationRequestControls, `provider`: String, `model`: String) {
        self.`capability` = `capability`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`provider` = `provider`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(AspectRatioImageGenerationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`input` = try container.decode(AspectRatioImageGenerationOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(AspectRatioImageGenerationOperationRequestControls.self, forKey: WireKey("controls"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","input","controls","provider","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AspectRatioImageGenerationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum AssetErrorEnvelopeErrorCode: String, Codable, Sendable, Equatable {
    case `assetInvalid` = "asset_invalid"
    case `assetNotFound` = "asset_not_found"
    case `assetExpired` = "asset_expired"
    case `assetDeleted` = "asset_deleted"
    case `assetInUse` = "asset_in_use"
    case `assetMimeMismatch` = "asset_mime_mismatch"
    case `assetTooLarge` = "asset_too_large"
    case `assetStoreError` = "asset_store_error"
}

public struct AssetErrorEnvelopeError: Codable, Sendable, Equatable {
    public var `code`: AssetErrorEnvelopeErrorCode
    public init(`code`: AssetErrorEnvelopeErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(AssetErrorEnvelopeErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AssetErrorEnvelopeError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct AssetErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: AssetErrorEnvelopeError
    public init(`error`: AssetErrorEnvelopeError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(AssetErrorEnvelopeError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AssetErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum AudioAssetMessageAttachmentType: String, Codable, Sendable, Equatable {
    case `audio` = "audio"
}

public struct AudioAssetMessageAttachment: Codable, Sendable, Equatable {
    public var `type`: AudioAssetMessageAttachmentType
    public var `mimeType`: String
    public var `assetId`: String
    public init(`type`: AudioAssetMessageAttachmentType, `mimeType`: String, `assetId`: String) {
        self.`type` = `type`
        self.`mimeType` = `mimeType`
        self.`assetId` = `assetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(AudioAssetMessageAttachmentType.self, forKey: WireKey("type"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`assetId` = try container.decode(String.self, forKey: WireKey("asset_id"))
        let known = Set(["type","mime_type","asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AudioAssetMessageAttachment: undeclared property") }
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidResponse("AudioAssetMessageAttachment.mime_type must be nonblank") }
    }
    public func encode(to encoder: any Encoder) throws {
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidRequest("AudioAssetMessageAttachment.mime_type must be nonblank") }
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`assetId`, forKey: WireKey("asset_id"))
    }
}

public enum AudioMessageAttachmentType: String, Codable, Sendable, Equatable {
    case `audio` = "audio"
}

public struct AudioMessageAttachment: Codable, Sendable, Equatable {
    public var `type`: AudioMessageAttachmentType
    public var `mimeType`: String
    public var `data`: String
    public init(`type`: AudioMessageAttachmentType, `mimeType`: String, `data`: String) {
        self.`type` = `type`
        self.`mimeType` = `mimeType`
        self.`data` = `data`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(AudioMessageAttachmentType.self, forKey: WireKey("type"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`data` = try container.decode(String.self, forKey: WireKey("data"))
        let known = Set(["type","mime_type","data"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AudioMessageAttachment: undeclared property") }
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidResponse("AudioMessageAttachment.mime_type must be nonblank") }
    }
    public func encode(to encoder: any Encoder) throws {
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidRequest("AudioMessageAttachment.mime_type must be nonblank") }
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`data`, forKey: WireKey("data"))
    }
}

public enum AvatarCreationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `avatarCreate` = "avatar.create"
}

public struct AvatarCreationOperationRequestInput: Codable, Sendable, Equatable {
    public var `name`: String
    public var `imageAssetId`: String
    public init(`name`: String, `imageAssetId`: String) {
        self.`name` = `name`
        self.`imageAssetId` = `imageAssetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`imageAssetId` = try container.decode(String.self, forKey: WireKey("image_asset_id"))
        let known = Set(["name","image_asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AvatarCreationOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`imageAssetId`, forKey: WireKey("image_asset_id"))
    }
}

public struct AvatarCreationOperationRequestControls: Codable, Sendable, Equatable {
    public init() {}
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        guard container.allKeys.isEmpty else { throw SDKError.invalidResponse("AvatarCreationOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws { _ = encoder.container(keyedBy: WireKey.self) }
}

public struct AvatarCreationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: AvatarCreationOperationRequestCapability
    public var `provider`: String
    public var `input`: AvatarCreationOperationRequestInput
    public var `controls`: AvatarCreationOperationRequestControls
    public init(`capability`: AvatarCreationOperationRequestCapability, `provider`: String, `input`: AvatarCreationOperationRequestInput, `controls`: AvatarCreationOperationRequestControls) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(AvatarCreationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(AvatarCreationOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(AvatarCreationOperationRequestControls.self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AvatarCreationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public enum AvatarVideoOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `avatarVideoGenerate` = "avatar.video.generate"
}

public struct AvatarVideoOperationRequestInput: Codable, Sendable, Equatable {
    public var `avatarId`: String
    public var `audioAssetId`: String
    public init(`avatarId`: String, `audioAssetId`: String) {
        self.`avatarId` = `avatarId`
        self.`audioAssetId` = `audioAssetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`avatarId` = try container.decode(String.self, forKey: WireKey("avatar_id"))
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        let known = Set(["avatar_id","audio_asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AvatarVideoOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`avatarId`, forKey: WireKey("avatar_id"))
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
    }
}

public enum AvatarVideoOperationRequestControlsEngine: String, Codable, Sendable, Equatable {
    case `avatarIv` = "avatar_iv"
}

public enum AvatarVideoOperationRequestControlsAspectRatio: String, Codable, Sendable, Equatable {
    case `169` = "16:9"
    case `916` = "9:16"
    case `11` = "1:1"
}

public enum AvatarVideoOperationRequestControlsResolution: String, Codable, Sendable, Equatable {
    case `720p` = "720p"
    case `1080p` = "1080p"
}

public enum AvatarVideoOperationRequestControlsExpressiveness: String, Codable, Sendable, Equatable {
    case `high` = "high"
    case `medium` = "medium"
    case `low` = "low"
}

public struct AvatarVideoOperationRequestControls: Codable, Sendable, Equatable {
    public var `engine`: AvatarVideoOperationRequestControlsEngine
    public var `aspectRatio`: AvatarVideoOperationRequestControlsAspectRatio
    public var `resolution`: AvatarVideoOperationRequestControlsResolution
    public var `title`: Presence<String>
    public var `motionPrompt`: Presence<String>
    public var `expressiveness`: Presence<AvatarVideoOperationRequestControlsExpressiveness>
    public init(`engine`: AvatarVideoOperationRequestControlsEngine, `aspectRatio`: AvatarVideoOperationRequestControlsAspectRatio, `resolution`: AvatarVideoOperationRequestControlsResolution, `title`: Presence<String> = .omitted, `motionPrompt`: Presence<String> = .omitted, `expressiveness`: Presence<AvatarVideoOperationRequestControlsExpressiveness> = .omitted) {
        self.`engine` = `engine`
        self.`aspectRatio` = `aspectRatio`
        self.`resolution` = `resolution`
        self.`title` = `title`
        self.`motionPrompt` = `motionPrompt`
        self.`expressiveness` = `expressiveness`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`engine` = try container.decode(AvatarVideoOperationRequestControlsEngine.self, forKey: WireKey("engine"))
        self.`aspectRatio` = try container.decode(AvatarVideoOperationRequestControlsAspectRatio.self, forKey: WireKey("aspect_ratio"))
        self.`resolution` = try container.decode(AvatarVideoOperationRequestControlsResolution.self, forKey: WireKey("resolution"))
        self.`title` = try container.presence(String.self, "title", nullable: false)
        self.`motionPrompt` = try container.presence(String.self, "motion_prompt", nullable: false)
        self.`expressiveness` = try container.presence(AvatarVideoOperationRequestControlsExpressiveness.self, "expressiveness", nullable: false)
        let known = Set(["engine","aspect_ratio","resolution","title","motion_prompt","expressiveness"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AvatarVideoOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`engine`, forKey: WireKey("engine"))
        try container.encode(`aspectRatio`, forKey: WireKey("aspect_ratio"))
        try container.encode(`resolution`, forKey: WireKey("resolution"))
        try container.encodePresence(`title`, "title", nullable: false)
        try container.encodePresence(`motionPrompt`, "motion_prompt", nullable: false)
        try container.encodePresence(`expressiveness`, "expressiveness", nullable: false)
    }
}

public struct AvatarVideoOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: AvatarVideoOperationRequestCapability
    public var `provider`: String
    public var `input`: AvatarVideoOperationRequestInput
    public var `controls`: AvatarVideoOperationRequestControls
    public init(`capability`: AvatarVideoOperationRequestCapability, `provider`: String, `input`: AvatarVideoOperationRequestInput, `controls`: AvatarVideoOperationRequestControls) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(AvatarVideoOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(AvatarVideoOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(AvatarVideoOperationRequestControls.self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("AvatarVideoOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public struct ClientFunction: Codable, Sendable, Equatable {
    public var `name`: String
    public var `description`: Presence<String>
    public var `parameters`: [String: JSONValue]
    public var `strict`: Presence<Bool>
    public init(`name`: String, `parameters`: [String: JSONValue], `description`: Presence<String> = .omitted, `strict`: Presence<Bool> = .omitted) {
        self.`name` = `name`
        self.`description` = `description`
        self.`parameters` = `parameters`
        self.`strict` = `strict`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`description` = try container.presence(String.self, "description", nullable: false)
        self.`parameters` = try container.decode([String: JSONValue].self, forKey: WireKey("parameters"))
        self.`strict` = try container.presence(Bool.self, "strict", nullable: true)
        let known = Set(["name","description","parameters","strict"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ClientFunction: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encodePresence(`description`, "description", nullable: false)
        try container.encode(`parameters`, forKey: WireKey("parameters"))
        try container.encodePresence(`strict`, "strict", nullable: true)
    }
}

public struct ClientFunctionCall: Codable, Sendable, Equatable {
    public var `id`: String
    public var `name`: String
    public var `arguments`: String
    public init(`id`: String, `name`: String, `arguments`: String) {
        self.`id` = `id`
        self.`name` = `name`
        self.`arguments` = `arguments`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        let known = Set(["id","name","arguments"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ClientFunctionCall: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
    }
}

public enum ClientToolChoiceMode: String, Codable, Sendable, Equatable {
    case `auto` = "auto"
    case `none` = "none"
    case `required` = "required"
    case `function` = "function"
}

public struct ClientToolChoice: Codable, Sendable, Equatable {
    public var `mode`: ClientToolChoiceMode
    public var `name`: Presence<String>
    public init(`mode`: ClientToolChoiceMode, `name`: Presence<String> = .omitted) {
        self.`mode` = `mode`
        self.`name` = `name`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`mode` = try container.decode(ClientToolChoiceMode.self, forKey: WireKey("mode"))
        self.`name` = try container.presence(String.self, "name", nullable: false)
        let known = Set(["mode","name"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ClientToolChoice: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`mode`, forKey: WireKey("mode"))
        try container.encodePresence(`name`, "name", nullable: false)
    }
}

public struct DictationRequest: Codable, Sendable, Equatable {
    public var `audio`: String
    public init(`audio`: String) {
        self.`audio` = `audio`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`audio` = try container.decode(String.self, forKey: WireKey("audio"))
        let known = Set(["audio"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`audio`, forKey: WireKey("audio"))
    }
}

public struct DictationResponse: Codable, Sendable, Equatable {
    public var `text`: String
    public init(`text`: String) {
        self.`text` = `text`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        let known = Set(["text"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictationResponse: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`text`, forKey: WireKey("text"))
    }
}

public enum DictatorAlignmentOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioAlign` = "audio.align"
}

public enum DictatorAlignmentOperationRequestProvider: String, Codable, Sendable, Equatable {
    case `dictator` = "dictator"
}

public struct DictatorAlignmentOperationRequestInput: Codable, Sendable, Equatable {
    public var `audioAssetId`: String
    public var `transcript`: String
    public init(`audioAssetId`: String, `transcript`: String) {
        self.`audioAssetId` = `audioAssetId`
        self.`transcript` = `transcript`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        self.`transcript` = try container.decode(String.self, forKey: WireKey("transcript"))
        let known = Set(["audio_asset_id","transcript"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorAlignmentOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
        try container.encode(`transcript`, forKey: WireKey("transcript"))
    }
}

public struct DictatorAlignmentOperationRequestControls: Codable, Sendable, Equatable {
    public var `language`: String
    public var `removePunctuation`: Presence<Bool>
    public init(`language`: String, `removePunctuation`: Presence<Bool> = .omitted) {
        self.`language` = `language`
        self.`removePunctuation` = `removePunctuation`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`language` = try container.decode(String.self, forKey: WireKey("language"))
        self.`removePunctuation` = try container.presence(Bool.self, "remove_punctuation", nullable: false)
        let known = Set(["language","remove_punctuation"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorAlignmentOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`language`, forKey: WireKey("language"))
        try container.encodePresence(`removePunctuation`, "remove_punctuation", nullable: false)
    }
}

public struct DictatorAlignmentOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: DictatorAlignmentOperationRequestCapability
    public var `provider`: DictatorAlignmentOperationRequestProvider
    public var `input`: DictatorAlignmentOperationRequestInput
    public var `controls`: DictatorAlignmentOperationRequestControls
    public var `model`: String
    public init(`capability`: DictatorAlignmentOperationRequestCapability, `provider`: DictatorAlignmentOperationRequestProvider, `input`: DictatorAlignmentOperationRequestInput, `controls`: DictatorAlignmentOperationRequestControls, `model`: String) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(DictatorAlignmentOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(DictatorAlignmentOperationRequestProvider.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(DictatorAlignmentOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(DictatorAlignmentOperationRequestControls.self, forKey: WireKey("controls"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","provider","input","controls","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorAlignmentOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public struct DictatorAudioInput: Codable, Sendable, Equatable {
    public var `audioAssetId`: String
    public init(`audioAssetId`: String) {
        self.`audioAssetId` = `audioAssetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        let known = Set(["audio_asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorAudioInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
    }
}

public enum DictatorDiarizationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioDiarize` = "audio.diarize"
}

public enum DictatorDiarizationOperationRequestProvider: String, Codable, Sendable, Equatable {
    case `dictator` = "dictator"
}

public indirect enum DictatorDiarizationOperationRequestControls: Codable, Sendable, Equatable {
    case `variant1`(JSONValue)
    case `variant2`(JSONValue)
    public init(from decoder: any Decoder) throws {
        if let value = try? JSONValue(from: decoder) { self = .`variant1`(value); return }
        if let value = try? JSONValue(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("DictatorDiarizationOperationRequestControls: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct DictatorDiarizationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: DictatorDiarizationOperationRequestCapability
    public var `provider`: DictatorDiarizationOperationRequestProvider
    public var `input`: DictatorAudioInput
    public var `controls`: DictatorDiarizationOperationRequestControls
    public var `model`: String
    public init(`capability`: DictatorDiarizationOperationRequestCapability, `provider`: DictatorDiarizationOperationRequestProvider, `input`: DictatorAudioInput, `controls`: DictatorDiarizationOperationRequestControls, `model`: String) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(DictatorDiarizationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(DictatorDiarizationOperationRequestProvider.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(DictatorAudioInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(DictatorDiarizationOperationRequestControls.self, forKey: WireKey("controls"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","provider","input","controls","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorDiarizationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public indirect enum DictatorLanguageControls: Codable, Sendable, Equatable {
    case `variant1`(JSONValue)
    case `variant2`(JSONValue)
    public init(from decoder: any Decoder) throws {
        if let value = try? JSONValue(from: decoder) { self = .`variant1`(value); return }
        if let value = try? JSONValue(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("DictatorLanguageControls: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum DictatorSpeechGenerationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioSpeechGenerate` = "audio.speech.generate"
}

public enum DictatorSpeechGenerationOperationRequestProvider: String, Codable, Sendable, Equatable {
    case `dictator` = "dictator"
}

public struct DictatorSpeechGenerationOperationRequestInput: Codable, Sendable, Equatable {
    public var `text`: String
    public var `voiceId`: String
    public init(`text`: String, `voiceId`: String) {
        self.`text` = `text`
        self.`voiceId` = `voiceId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        self.`voiceId` = try container.decode(String.self, forKey: WireKey("voice_id"))
        let known = Set(["text","voice_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorSpeechGenerationOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`text`, forKey: WireKey("text"))
        try container.encode(`voiceId`, forKey: WireKey("voice_id"))
    }
}

public enum DictatorSpeechGenerationOperationRequestControlsTextFormat: String, Codable, Sendable, Equatable {
    case `plain` = "plain"
    case `higgsControlTokens` = "higgs_control_tokens"
}

public struct DictatorSpeechGenerationOperationRequestControls: Codable, Sendable, Equatable {
    public var `language`: String
    public var `textFormat`: DictatorSpeechGenerationOperationRequestControlsTextFormat
    public var `sampleRateHz`: Int64
    public var `maxDurationSeconds`: Presence<Decimal>
    public var `includeTimeline`: Presence<Bool>
    public init(`language`: String, `textFormat`: DictatorSpeechGenerationOperationRequestControlsTextFormat, `sampleRateHz`: Int64, `maxDurationSeconds`: Presence<Decimal> = .omitted, `includeTimeline`: Presence<Bool> = .omitted) {
        self.`language` = `language`
        self.`textFormat` = `textFormat`
        self.`sampleRateHz` = `sampleRateHz`
        self.`maxDurationSeconds` = `maxDurationSeconds`
        self.`includeTimeline` = `includeTimeline`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`language` = try container.decode(String.self, forKey: WireKey("language"))
        self.`textFormat` = try container.decode(DictatorSpeechGenerationOperationRequestControlsTextFormat.self, forKey: WireKey("text_format"))
        self.`sampleRateHz` = try container.decode(Int64.self, forKey: WireKey("sample_rate_hz"))
        self.`maxDurationSeconds` = try container.presence(Decimal.self, "max_duration_seconds", nullable: false)
        self.`includeTimeline` = try container.presence(Bool.self, "include_timeline", nullable: false)
        let known = Set(["language","text_format","sample_rate_hz","max_duration_seconds","include_timeline"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorSpeechGenerationOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`language`, forKey: WireKey("language"))
        try container.encode(`textFormat`, forKey: WireKey("text_format"))
        try container.encode(`sampleRateHz`, forKey: WireKey("sample_rate_hz"))
        try container.encodePresence(`maxDurationSeconds`, "max_duration_seconds", nullable: false)
        try container.encodePresence(`includeTimeline`, "include_timeline", nullable: false)
    }
}

public struct DictatorSpeechGenerationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: DictatorSpeechGenerationOperationRequestCapability
    public var `provider`: DictatorSpeechGenerationOperationRequestProvider
    public var `input`: DictatorSpeechGenerationOperationRequestInput
    public var `controls`: DictatorSpeechGenerationOperationRequestControls
    public var `model`: String
    public init(`capability`: DictatorSpeechGenerationOperationRequestCapability, `provider`: DictatorSpeechGenerationOperationRequestProvider, `input`: DictatorSpeechGenerationOperationRequestInput, `controls`: DictatorSpeechGenerationOperationRequestControls, `model`: String) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(DictatorSpeechGenerationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(DictatorSpeechGenerationOperationRequestProvider.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(DictatorSpeechGenerationOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(DictatorSpeechGenerationOperationRequestControls.self, forKey: WireKey("controls"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","provider","input","controls","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorSpeechGenerationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum DictatorSubtitleOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `subtitlesCreate` = "subtitles.create"
}

public enum DictatorSubtitleOperationRequestProvider: String, Codable, Sendable, Equatable {
    case `dictator` = "dictator"
}

public struct DictatorSubtitleOperationRequestInput: Codable, Sendable, Equatable {
    public var `audioAssetId`: String
    public var `transcript`: Presence<String>
    public init(`audioAssetId`: String, `transcript`: Presence<String> = .omitted) {
        self.`audioAssetId` = `audioAssetId`
        self.`transcript` = `transcript`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        self.`transcript` = try container.presence(String.self, "transcript", nullable: false)
        let known = Set(["audio_asset_id","transcript"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorSubtitleOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
        try container.encodePresence(`transcript`, "transcript", nullable: false)
    }
}

public indirect enum DictatorSubtitleOperationRequestControls: Codable, Sendable, Equatable {
    case `variant1`(JSONValue)
    case `variant2`(JSONValue)
    public init(from decoder: any Decoder) throws {
        if let value = try? JSONValue(from: decoder) { self = .`variant1`(value); return }
        if let value = try? JSONValue(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("DictatorSubtitleOperationRequestControls: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct DictatorSubtitleOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: DictatorSubtitleOperationRequestCapability
    public var `provider`: DictatorSubtitleOperationRequestProvider
    public var `input`: DictatorSubtitleOperationRequestInput
    public var `controls`: DictatorSubtitleOperationRequestControls
    public var `model`: String
    public init(`capability`: DictatorSubtitleOperationRequestCapability, `provider`: DictatorSubtitleOperationRequestProvider, `input`: DictatorSubtitleOperationRequestInput, `controls`: DictatorSubtitleOperationRequestControls, `model`: String) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(DictatorSubtitleOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(DictatorSubtitleOperationRequestProvider.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(DictatorSubtitleOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(DictatorSubtitleOperationRequestControls.self, forKey: WireKey("controls"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","provider","input","controls","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorSubtitleOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum DictatorTranscriptionOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioTranscribe` = "audio.transcribe"
}

public enum DictatorTranscriptionOperationRequestProvider: String, Codable, Sendable, Equatable {
    case `dictator` = "dictator"
}

public struct DictatorTranscriptionOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: DictatorTranscriptionOperationRequestCapability
    public var `provider`: DictatorTranscriptionOperationRequestProvider
    public var `input`: DictatorAudioInput
    public var `controls`: DictatorLanguageControls
    public var `model`: String
    public init(`capability`: DictatorTranscriptionOperationRequestCapability, `provider`: DictatorTranscriptionOperationRequestProvider, `input`: DictatorAudioInput, `controls`: DictatorLanguageControls, `model`: String) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(DictatorTranscriptionOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(DictatorTranscriptionOperationRequestProvider.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(DictatorAudioInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(DictatorLanguageControls.self, forKey: WireKey("controls"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","provider","input","controls","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorTranscriptionOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum DictatorVoiceExtractionOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioVoiceExtract` = "audio.voice.extract"
}

public enum DictatorVoiceExtractionOperationRequestProvider: String, Codable, Sendable, Equatable {
    case `dictator` = "dictator"
}

public struct DictatorVoiceExtractionOperationRequestInput: Codable, Sendable, Equatable {
    public var `audioAssetId`: String
    public var `transcript`: String
    public var `displayName`: String
    public var `language`: String
    public init(`audioAssetId`: String, `transcript`: String, `displayName`: String, `language`: String) {
        self.`audioAssetId` = `audioAssetId`
        self.`transcript` = `transcript`
        self.`displayName` = `displayName`
        self.`language` = `language`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        self.`transcript` = try container.decode(String.self, forKey: WireKey("transcript"))
        self.`displayName` = try container.decode(String.self, forKey: WireKey("display_name"))
        self.`language` = try container.decode(String.self, forKey: WireKey("language"))
        let known = Set(["audio_asset_id","transcript","display_name","language"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorVoiceExtractionOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
        try container.encode(`transcript`, forKey: WireKey("transcript"))
        try container.encode(`displayName`, forKey: WireKey("display_name"))
        try container.encode(`language`, forKey: WireKey("language"))
    }
}

public struct DictatorVoiceExtractionOperationRequestControls: Codable, Sendable, Equatable {
    public var `durationSeconds`: Presence<Decimal>
    public var `modelSize`: Presence<String>
    public init(`durationSeconds`: Presence<Decimal> = .omitted, `modelSize`: Presence<String> = .omitted) {
        self.`durationSeconds` = `durationSeconds`
        self.`modelSize` = `modelSize`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`durationSeconds` = try container.presence(Decimal.self, "duration_seconds", nullable: false)
        self.`modelSize` = try container.presence(String.self, "model_size", nullable: false)
        let known = Set(["duration_seconds","model_size"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorVoiceExtractionOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`durationSeconds`, "duration_seconds", nullable: false)
        try container.encodePresence(`modelSize`, "model_size", nullable: false)
    }
}

public struct DictatorVoiceExtractionOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: DictatorVoiceExtractionOperationRequestCapability
    public var `provider`: DictatorVoiceExtractionOperationRequestProvider
    public var `input`: DictatorVoiceExtractionOperationRequestInput
    public var `controls`: DictatorVoiceExtractionOperationRequestControls
    public var `model`: String
    public init(`capability`: DictatorVoiceExtractionOperationRequestCapability, `provider`: DictatorVoiceExtractionOperationRequestProvider, `input`: DictatorVoiceExtractionOperationRequestInput, `controls`: DictatorVoiceExtractionOperationRequestControls, `model`: String) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(DictatorVoiceExtractionOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(DictatorVoiceExtractionOperationRequestProvider.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(DictatorVoiceExtractionOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(DictatorVoiceExtractionOperationRequestControls.self, forKey: WireKey("controls"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","provider","input","controls","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("DictatorVoiceExtractionOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public typealias ExactNonnegativeDecimal = String

public enum FinancialQuoteState: String, Codable, Sendable, Equatable {
    case `reserved` = "reserved"
    case `consumed` = "consumed"
    case `expired` = "expired"
    case `released` = "released"
}

public enum FinancialQuoteExecutionKind: String, Codable, Sendable, Equatable {
    case `nativeV2` = "native_v2"
    case `mediaOperation` = "media_operation"
}

public enum FinancialQuoteCurrency: String, Codable, Sendable, Equatable {
    case `uSD` = "USD"
}

public struct FinancialQuote: Codable, Sendable, Equatable {
    public var `id`: String
    public var `revision`: Int64
    public var `state`: FinancialQuoteState
    public var `executionKind`: FinancialQuoteExecutionKind
    public var `processingDigest`: String
    public var `requestDigest`: String
    public var `priceSnapshotDigest`: String
    public var `requestId`: String
    public var `reservationId`: String
    public var `pricingRevision`: String
    public var `currency`: FinancialQuoteCurrency
    public var `maximumCents`: String
    public var `expiresAt`: String
    public var `createdAt`: String
    public var `updatedAt`: String
    public var `executionId`: String
    public init(`id`: String, `revision`: Int64, `state`: FinancialQuoteState, `executionKind`: FinancialQuoteExecutionKind, `processingDigest`: String, `requestDigest`: String, `priceSnapshotDigest`: String, `requestId`: String, `reservationId`: String, `pricingRevision`: String, `currency`: FinancialQuoteCurrency, `maximumCents`: String, `expiresAt`: String, `createdAt`: String, `updatedAt`: String, `executionId`: String) {
        self.`id` = `id`
        self.`revision` = `revision`
        self.`state` = `state`
        self.`executionKind` = `executionKind`
        self.`processingDigest` = `processingDigest`
        self.`requestDigest` = `requestDigest`
        self.`priceSnapshotDigest` = `priceSnapshotDigest`
        self.`requestId` = `requestId`
        self.`reservationId` = `reservationId`
        self.`pricingRevision` = `pricingRevision`
        self.`currency` = `currency`
        self.`maximumCents` = `maximumCents`
        self.`expiresAt` = `expiresAt`
        self.`createdAt` = `createdAt`
        self.`updatedAt` = `updatedAt`
        self.`executionId` = `executionId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`revision` = try container.decode(Int64.self, forKey: WireKey("revision"))
        self.`state` = try container.decode(FinancialQuoteState.self, forKey: WireKey("state"))
        self.`executionKind` = try container.decode(FinancialQuoteExecutionKind.self, forKey: WireKey("execution_kind"))
        self.`processingDigest` = try container.decode(String.self, forKey: WireKey("processing_digest"))
        self.`requestDigest` = try container.decode(String.self, forKey: WireKey("request_digest"))
        self.`priceSnapshotDigest` = try container.decode(String.self, forKey: WireKey("price_snapshot_digest"))
        self.`requestId` = try container.decode(String.self, forKey: WireKey("request_id"))
        self.`reservationId` = try container.decode(String.self, forKey: WireKey("reservation_id"))
        self.`pricingRevision` = try container.decode(String.self, forKey: WireKey("pricing_revision"))
        self.`currency` = try container.decode(FinancialQuoteCurrency.self, forKey: WireKey("currency"))
        self.`maximumCents` = try container.decode(String.self, forKey: WireKey("maximum_cents"))
        self.`expiresAt` = try container.decode(String.self, forKey: WireKey("expires_at"))
        self.`createdAt` = try container.decode(String.self, forKey: WireKey("created_at"))
        self.`updatedAt` = try container.decode(String.self, forKey: WireKey("updated_at"))
        self.`executionId` = try container.decode(String.self, forKey: WireKey("execution_id"))
        let known = Set(["id","revision","state","execution_kind","processing_digest","request_digest","price_snapshot_digest","request_id","reservation_id","pricing_revision","currency","maximum_cents","expires_at","created_at","updated_at","execution_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("FinancialQuote: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`revision`, forKey: WireKey("revision"))
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`executionKind`, forKey: WireKey("execution_kind"))
        try container.encode(`processingDigest`, forKey: WireKey("processing_digest"))
        try container.encode(`requestDigest`, forKey: WireKey("request_digest"))
        try container.encode(`priceSnapshotDigest`, forKey: WireKey("price_snapshot_digest"))
        try container.encode(`requestId`, forKey: WireKey("request_id"))
        try container.encode(`reservationId`, forKey: WireKey("reservation_id"))
        try container.encode(`pricingRevision`, forKey: WireKey("pricing_revision"))
        try container.encode(`currency`, forKey: WireKey("currency"))
        try container.encode(`maximumCents`, forKey: WireKey("maximum_cents"))
        try container.encode(`expiresAt`, forKey: WireKey("expires_at"))
        try container.encode(`createdAt`, forKey: WireKey("created_at"))
        try container.encode(`updatedAt`, forKey: WireKey("updated_at"))
        try container.encode(`executionId`, forKey: WireKey("execution_id"))
    }
}

public struct FinancialQuoteErrorError: Codable, Sendable, Equatable {
    public var `code`: String
    public var `message`: Presence<String>
    public var additionalProperties: [String: JSONValue]
    public init(`code`: String, `message`: Presence<String> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`code` = `code`
        self.`message` = `message`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(String.self, forKey: WireKey("code"))
        self.`message` = try container.presence(String.self, "message", nullable: false)
        let known = Set(["code","message"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encodePresence(`message`, "message", nullable: false)
        let known = Set(["code","message"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public struct FinancialQuoteError: Codable, Sendable, Equatable {
    public var `error`: FinancialQuoteErrorError
    public var additionalProperties: [String: JSONValue]
    public init(`error`: FinancialQuoteErrorError, additionalProperties: [String: JSONValue] = [:]) {
        self.`error` = `error`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(FinancialQuoteErrorError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
        let known = Set(["error"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum FinancialQuoteInputIntentVariant1Kind: String, Codable, Sendable, Equatable {
    case `nativeV2` = "native_v2"
}

public struct FinancialQuoteInputIntentVariant1Request: Codable, Sendable, Equatable {
    public var `tools`: Presence<[ClientFunction]>
    public var `toolChoice`: Presence<ClientToolChoice>
    public var `parallelToolCalls`: Presence<Bool>
    public var `messages`: [V2ChatMessage]
    public var `model`: String
    public var `webSearch`: Presence<Bool>
    public var `maxTokens`: Presence<Int64>
    public var `reasoningEffort`: Presence<String>
    public var `structuredOutput`: StructuredOutput
    public init(`messages`: [V2ChatMessage], `model`: String, `structuredOutput`: StructuredOutput, `tools`: Presence<[ClientFunction]> = .omitted, `toolChoice`: Presence<ClientToolChoice> = .omitted, `parallelToolCalls`: Presence<Bool> = .omitted, `webSearch`: Presence<Bool> = .omitted, `maxTokens`: Presence<Int64> = .omitted, `reasoningEffort`: Presence<String> = .omitted) {
        self.`tools` = `tools`
        self.`toolChoice` = `toolChoice`
        self.`parallelToolCalls` = `parallelToolCalls`
        self.`messages` = `messages`
        self.`model` = `model`
        self.`webSearch` = `webSearch`
        self.`maxTokens` = `maxTokens`
        self.`reasoningEffort` = `reasoningEffort`
        self.`structuredOutput` = `structuredOutput`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`tools` = try container.presence([ClientFunction].self, "tools", nullable: false)
        self.`toolChoice` = try container.presence(ClientToolChoice.self, "tool_choice", nullable: false)
        self.`parallelToolCalls` = try container.presence(Bool.self, "parallel_tool_calls", nullable: false)
        self.`messages` = try container.decode([V2ChatMessage].self, forKey: WireKey("messages"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`webSearch` = try container.presence(Bool.self, "web_search", nullable: false)
        self.`maxTokens` = try container.presence(Int64.self, "max_tokens", nullable: false)
        self.`reasoningEffort` = try container.presence(String.self, "reasoning_effort", nullable: false)
        self.`structuredOutput` = try container.decode(StructuredOutput.self, forKey: WireKey("structured_output"))
        let known = Set(["tools","tool_choice","parallel_tool_calls","messages","model","web_search","max_tokens","reasoning_effort","structured_output"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("FinancialQuoteInputIntentVariant1Request: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`tools`, "tools", nullable: false)
        try container.encodePresence(`toolChoice`, "tool_choice", nullable: false)
        try container.encodePresence(`parallelToolCalls`, "parallel_tool_calls", nullable: false)
        try container.encode(`messages`, forKey: WireKey("messages"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encodePresence(`webSearch`, "web_search", nullable: false)
        try container.encodePresence(`maxTokens`, "max_tokens", nullable: false)
        try container.encodePresence(`reasoningEffort`, "reasoning_effort", nullable: false)
        try container.encode(`structuredOutput`, forKey: WireKey("structured_output"))
    }
}

public struct FinancialQuoteInputIntentVariant1: Codable, Sendable, Equatable {
    public var `kind`: FinancialQuoteInputIntentVariant1Kind
    public var `provider`: String
    public var `store`: Presence<Bool>
    public var `request`: FinancialQuoteInputIntentVariant1Request
    public init(`kind`: FinancialQuoteInputIntentVariant1Kind, `provider`: String, `request`: FinancialQuoteInputIntentVariant1Request, `store`: Presence<Bool> = .omitted) {
        self.`kind` = `kind`
        self.`provider` = `provider`
        self.`store` = `store`
        self.`request` = `request`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`kind` = try container.decode(FinancialQuoteInputIntentVariant1Kind.self, forKey: WireKey("kind"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`store` = try container.presence(Bool.self, "store", nullable: false)
        self.`request` = try container.decode(FinancialQuoteInputIntentVariant1Request.self, forKey: WireKey("request"))
        let known = Set(["kind","provider","store","request"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("FinancialQuoteInputIntentVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`kind`, forKey: WireKey("kind"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encodePresence(`store`, "store", nullable: false)
        try container.encode(`request`, forKey: WireKey("request"))
    }
}

public enum FinancialQuoteInputIntentVariant2Kind: String, Codable, Sendable, Equatable {
    case `mediaOperation` = "media_operation"
}

public indirect enum FinancialQuoteInputIntentVariant2Request: Codable, Sendable, Equatable {
    case `videoLipSyncOperationRequest`(VideoLipSyncOperationRequest)
    case `videoTranslationOperationRequest`(VideoTranslationOperationRequest)
    case `avatarCreationOperationRequest`(AvatarCreationOperationRequest)
    case `avatarVideoOperationRequest`(AvatarVideoOperationRequest)
    case `imageGenerationOperationRequest`(ImageGenerationOperationRequest)
    case `imageEditingOperationRequest`(ImageEditingOperationRequest)
    case `videoGenerationOperationRequest`(VideoGenerationOperationRequest)
    case `dictatorTranscriptionOperationRequest`(DictatorTranscriptionOperationRequest)
    case `dictatorDiarizationOperationRequest`(DictatorDiarizationOperationRequest)
    case `dictatorAlignmentOperationRequest`(DictatorAlignmentOperationRequest)
    case `providerAlignmentOperationRequest`(ProviderAlignmentOperationRequest)
    case `providerDictionaryOperationRequest`(ProviderDictionaryOperationRequest)
    case `dictatorSubtitleOperationRequest`(DictatorSubtitleOperationRequest)
    case `providerSpeechConversionOperationRequest`(ProviderSpeechConversionOperationRequest)
    case `providerSpeechGenerationOperationRequest`(ProviderSpeechGenerationOperationRequest)
    case `dictatorSpeechGenerationOperationRequest`(DictatorSpeechGenerationOperationRequest)
    case `dictatorVoiceExtractionOperationRequest`(DictatorVoiceExtractionOperationRequest)
    public init(from decoder: any Decoder) throws {
        if let value = try? VideoLipSyncOperationRequest(from: decoder) { self = .`videoLipSyncOperationRequest`(value); return }
        if let value = try? VideoTranslationOperationRequest(from: decoder) { self = .`videoTranslationOperationRequest`(value); return }
        if let value = try? AvatarCreationOperationRequest(from: decoder) { self = .`avatarCreationOperationRequest`(value); return }
        if let value = try? AvatarVideoOperationRequest(from: decoder) { self = .`avatarVideoOperationRequest`(value); return }
        if let value = try? ImageGenerationOperationRequest(from: decoder) { self = .`imageGenerationOperationRequest`(value); return }
        if let value = try? ImageEditingOperationRequest(from: decoder) { self = .`imageEditingOperationRequest`(value); return }
        if let value = try? VideoGenerationOperationRequest(from: decoder) { self = .`videoGenerationOperationRequest`(value); return }
        if let value = try? DictatorTranscriptionOperationRequest(from: decoder) { self = .`dictatorTranscriptionOperationRequest`(value); return }
        if let value = try? DictatorDiarizationOperationRequest(from: decoder) { self = .`dictatorDiarizationOperationRequest`(value); return }
        if let value = try? DictatorAlignmentOperationRequest(from: decoder) { self = .`dictatorAlignmentOperationRequest`(value); return }
        if let value = try? ProviderAlignmentOperationRequest(from: decoder) { self = .`providerAlignmentOperationRequest`(value); return }
        if let value = try? ProviderDictionaryOperationRequest(from: decoder) { self = .`providerDictionaryOperationRequest`(value); return }
        if let value = try? DictatorSubtitleOperationRequest(from: decoder) { self = .`dictatorSubtitleOperationRequest`(value); return }
        if let value = try? ProviderSpeechConversionOperationRequest(from: decoder) { self = .`providerSpeechConversionOperationRequest`(value); return }
        if let value = try? ProviderSpeechGenerationOperationRequest(from: decoder) { self = .`providerSpeechGenerationOperationRequest`(value); return }
        if let value = try? DictatorSpeechGenerationOperationRequest(from: decoder) { self = .`dictatorSpeechGenerationOperationRequest`(value); return }
        if let value = try? DictatorVoiceExtractionOperationRequest(from: decoder) { self = .`dictatorVoiceExtractionOperationRequest`(value); return }
        throw SDKError.invalidResponse("FinancialQuoteInputIntentVariant2Request: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`videoLipSyncOperationRequest`(let value): try value.encode(to: encoder)
        case .`videoTranslationOperationRequest`(let value): try value.encode(to: encoder)
        case .`avatarCreationOperationRequest`(let value): try value.encode(to: encoder)
        case .`avatarVideoOperationRequest`(let value): try value.encode(to: encoder)
        case .`imageGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`imageEditingOperationRequest`(let value): try value.encode(to: encoder)
        case .`videoGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorTranscriptionOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorDiarizationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorAlignmentOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerAlignmentOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerDictionaryOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorSubtitleOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerSpeechConversionOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerSpeechGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorSpeechGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorVoiceExtractionOperationRequest`(let value): try value.encode(to: encoder)
        }
    }
}

public struct FinancialQuoteInputIntentVariant2: Codable, Sendable, Equatable {
    public var `kind`: FinancialQuoteInputIntentVariant2Kind
    public var `provider`: String
    public var `request`: FinancialQuoteInputIntentVariant2Request
    public init(`kind`: FinancialQuoteInputIntentVariant2Kind, `provider`: String, `request`: FinancialQuoteInputIntentVariant2Request) {
        self.`kind` = `kind`
        self.`provider` = `provider`
        self.`request` = `request`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`kind` = try container.decode(FinancialQuoteInputIntentVariant2Kind.self, forKey: WireKey("kind"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`request` = try container.decode(FinancialQuoteInputIntentVariant2Request.self, forKey: WireKey("request"))
        let known = Set(["kind","provider","request"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("FinancialQuoteInputIntentVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`kind`, forKey: WireKey("kind"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`request`, forKey: WireKey("request"))
    }
}

public indirect enum FinancialQuoteInputIntent: Codable, Sendable, Equatable {
    case `variant1`(FinancialQuoteInputIntentVariant1)
    case `variant2`(FinancialQuoteInputIntentVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? FinancialQuoteInputIntentVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? FinancialQuoteInputIntentVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("FinancialQuoteInputIntent: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct FinancialQuoteInput: Codable, Sendable, Equatable {
    public var `processingDigest`: String
    public var `intent`: FinancialQuoteInputIntent
    public init(`processingDigest`: String, `intent`: FinancialQuoteInputIntent) {
        self.`processingDigest` = `processingDigest`
        self.`intent` = `intent`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`processingDigest` = try container.decode(String.self, forKey: WireKey("processing_digest"))
        self.`intent` = try container.decode(FinancialQuoteInputIntent.self, forKey: WireKey("intent"))
        let known = Set(["processing_digest","intent"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("FinancialQuoteInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`processingDigest`, forKey: WireKey("processing_digest"))
        try container.encode(`intent`, forKey: WireKey("intent"))
    }
}

public enum ImageAssetMessageAttachmentType: String, Codable, Sendable, Equatable {
    case `image` = "image"
}

public struct ImageAssetMessageAttachment: Codable, Sendable, Equatable {
    public var `type`: ImageAssetMessageAttachmentType
    public var `mimeType`: String
    public var `assetId`: String
    public init(`type`: ImageAssetMessageAttachmentType, `mimeType`: String, `assetId`: String) {
        self.`type` = `type`
        self.`mimeType` = `mimeType`
        self.`assetId` = `assetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(ImageAssetMessageAttachmentType.self, forKey: WireKey("type"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`assetId` = try container.decode(String.self, forKey: WireKey("asset_id"))
        let known = Set(["type","mime_type","asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ImageAssetMessageAttachment: undeclared property") }
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidResponse("ImageAssetMessageAttachment.mime_type must be nonblank") }
    }
    public func encode(to encoder: any Encoder) throws {
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidRequest("ImageAssetMessageAttachment.mime_type must be nonblank") }
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`assetId`, forKey: WireKey("asset_id"))
    }
}

public enum ImageEditingOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `imageEdit` = "image.edit"
}

public indirect enum ImageEditingOperationRequestInput: Codable, Sendable, Equatable {
    case `variant1`(JSONValue)
    case `variant2`(JSONValue)
    public init(from decoder: any Decoder) throws {
        if let value = try? JSONValue(from: decoder) { self = .`variant1`(value); return }
        if let value = try? JSONValue(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("ImageEditingOperationRequestInput: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct ImageEditingOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: ImageEditingOperationRequestCapability
    public var `input`: ImageEditingOperationRequestInput
    public var `controls`: ImageGenerationControls
    public var `provider`: String
    public var `model`: String
    public init(`capability`: ImageEditingOperationRequestCapability, `input`: ImageEditingOperationRequestInput, `controls`: ImageGenerationControls, `provider`: String, `model`: String) {
        self.`capability` = `capability`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`provider` = `provider`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(ImageEditingOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`input` = try container.decode(ImageEditingOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(ImageGenerationControls.self, forKey: WireKey("controls"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","input","controls","provider","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ImageEditingOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum ImageGenerationControlsSurface: String, Codable, Sendable, Equatable {
    case `images` = "images"
    case `responses` = "responses"
}

public enum ImageGenerationControlsQuality: String, Codable, Sendable, Equatable {
    case `low` = "low"
    case `medium` = "medium"
    case `high` = "high"
    case `xhigh` = "xhigh"
    case `max` = "max"
    case `auto` = "auto"
}

public enum ImageGenerationControlsBackground: String, Codable, Sendable, Equatable {
    case `opaque` = "opaque"
    case `transparent` = "transparent"
    case `auto` = "auto"
}

public enum ImageGenerationControlsOutputFormat: String, Codable, Sendable, Equatable {
    case `png` = "png"
    case `jpeg` = "jpeg"
    case `webp` = "webp"
}

public struct ImageGenerationControls: Codable, Sendable, Equatable {
    public var `surface`: ImageGenerationControlsSurface
    public var `responsesModel`: Presence<String>
    public var `quality`: ImageGenerationControlsQuality
    public var `size`: String
    public var `background`: ImageGenerationControlsBackground
    public var `outputFormat`: ImageGenerationControlsOutputFormat
    public var `outputCompression`: Presence<Int64>
    public var `outputCount`: Int64
    public var `stream`: Presence<Bool>
    public var `partialImages`: Presence<Int64>
    public init(`surface`: ImageGenerationControlsSurface, `quality`: ImageGenerationControlsQuality, `size`: String, `background`: ImageGenerationControlsBackground, `outputFormat`: ImageGenerationControlsOutputFormat, `outputCount`: Int64, `responsesModel`: Presence<String> = .omitted, `outputCompression`: Presence<Int64> = .omitted, `stream`: Presence<Bool> = .omitted, `partialImages`: Presence<Int64> = .omitted) {
        self.`surface` = `surface`
        self.`responsesModel` = `responsesModel`
        self.`quality` = `quality`
        self.`size` = `size`
        self.`background` = `background`
        self.`outputFormat` = `outputFormat`
        self.`outputCompression` = `outputCompression`
        self.`outputCount` = `outputCount`
        self.`stream` = `stream`
        self.`partialImages` = `partialImages`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`surface` = try container.decode(ImageGenerationControlsSurface.self, forKey: WireKey("surface"))
        self.`responsesModel` = try container.presence(String.self, "responses_model", nullable: false)
        self.`quality` = try container.decode(ImageGenerationControlsQuality.self, forKey: WireKey("quality"))
        self.`size` = try container.decode(String.self, forKey: WireKey("size"))
        self.`background` = try container.decode(ImageGenerationControlsBackground.self, forKey: WireKey("background"))
        self.`outputFormat` = try container.decode(ImageGenerationControlsOutputFormat.self, forKey: WireKey("output_format"))
        self.`outputCompression` = try container.presence(Int64.self, "output_compression", nullable: false)
        self.`outputCount` = try container.decode(Int64.self, forKey: WireKey("output_count"))
        self.`stream` = try container.presence(Bool.self, "stream", nullable: false)
        self.`partialImages` = try container.presence(Int64.self, "partial_images", nullable: false)
        let known = Set(["surface","responses_model","quality","size","background","output_format","output_compression","output_count","stream","partial_images"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ImageGenerationControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`surface`, forKey: WireKey("surface"))
        try container.encodePresence(`responsesModel`, "responses_model", nullable: false)
        try container.encode(`quality`, forKey: WireKey("quality"))
        try container.encode(`size`, forKey: WireKey("size"))
        try container.encode(`background`, forKey: WireKey("background"))
        try container.encode(`outputFormat`, forKey: WireKey("output_format"))
        try container.encodePresence(`outputCompression`, "output_compression", nullable: false)
        try container.encode(`outputCount`, forKey: WireKey("output_count"))
        try container.encodePresence(`stream`, "stream", nullable: false)
        try container.encodePresence(`partialImages`, "partial_images", nullable: false)
    }
}

public indirect enum ImageGenerationOperationRequest: Codable, Sendable, Equatable {
    case `surfaceImageGenerationOperationRequest`(SurfaceImageGenerationOperationRequest)
    case `aspectRatioImageGenerationOperationRequest`(AspectRatioImageGenerationOperationRequest)
    public init(from decoder: any Decoder) throws {
        if let value = try? SurfaceImageGenerationOperationRequest(from: decoder) { self = .`surfaceImageGenerationOperationRequest`(value); return }
        if let value = try? AspectRatioImageGenerationOperationRequest(from: decoder) { self = .`aspectRatioImageGenerationOperationRequest`(value); return }
        throw SDKError.invalidResponse("ImageGenerationOperationRequest: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`surfaceImageGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`aspectRatioImageGenerationOperationRequest`(let value): try value.encode(to: encoder)
        }
    }
}

public enum ImageMessageAttachmentType: String, Codable, Sendable, Equatable {
    case `image` = "image"
}

public struct ImageMessageAttachment: Codable, Sendable, Equatable {
    public var `type`: ImageMessageAttachmentType
    public var `mimeType`: String
    public var `data`: String
    public init(`type`: ImageMessageAttachmentType, `mimeType`: String, `data`: String) {
        self.`type` = `type`
        self.`mimeType` = `mimeType`
        self.`data` = `data`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(ImageMessageAttachmentType.self, forKey: WireKey("type"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`data` = try container.decode(String.self, forKey: WireKey("data"))
        let known = Set(["type","mime_type","data"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ImageMessageAttachment: undeclared property") }
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidResponse("ImageMessageAttachment.mime_type must be nonblank") }
    }
    public func encode(to encoder: any Encoder) throws {
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidRequest("ImageMessageAttachment.mime_type must be nonblank") }
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`data`, forKey: WireKey("data"))
    }
}

public typealias ImageSurfaceOperationRequest = JSONValue

public struct MediaCapabilitiesRoutesItem: Codable, Sendable, Equatable {
    public var `capability`: String
    public var `provider`: String
    public var `model`: String
    public var `controls`: [[String: JSONValue]]
    public var `limits`: [[String: JSONValue]]
    public init(`capability`: String, `provider`: String, `model`: String, `controls`: [[String: JSONValue]], `limits`: [[String: JSONValue]]) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`model` = `model`
        self.`controls` = `controls`
        self.`limits` = `limits`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(String.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`controls` = try container.decode([[String: JSONValue]].self, forKey: WireKey("controls"))
        self.`limits` = try container.decode([[String: JSONValue]].self, forKey: WireKey("limits"))
        let known = Set(["capability","provider","model","controls","limits"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaCapabilitiesRoutesItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`limits`, forKey: WireKey("limits"))
    }
}

public struct MediaCapabilities: Codable, Sendable, Equatable {
    public var `services`: [MediaCapabilityService]
    public var `resources`: [ProviderResource]
    public var `catalogRevision`: String
    public var `routes`: [MediaCapabilitiesRoutesItem]
    public init(`services`: [MediaCapabilityService], `resources`: [ProviderResource], `catalogRevision`: String, `routes`: [MediaCapabilitiesRoutesItem]) {
        self.`services` = `services`
        self.`resources` = `resources`
        self.`catalogRevision` = `catalogRevision`
        self.`routes` = `routes`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`services` = try container.decode([MediaCapabilityService].self, forKey: WireKey("services"))
        self.`resources` = try container.decode([ProviderResource].self, forKey: WireKey("resources"))
        self.`catalogRevision` = try container.decode(String.self, forKey: WireKey("catalog_revision"))
        self.`routes` = try container.decode([MediaCapabilitiesRoutesItem].self, forKey: WireKey("routes"))
        let known = Set(["services","resources","catalog_revision","routes"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaCapabilities: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`services`, forKey: WireKey("services"))
        try container.encode(`resources`, forKey: WireKey("resources"))
        try container.encode(`catalogRevision`, forKey: WireKey("catalog_revision"))
        try container.encode(`routes`, forKey: WireKey("routes"))
    }
}

public enum MediaCapabilityServiceCapability: String, Codable, Sendable, Equatable {
    case `audioAlign` = "audio.align"
    case `audioDictionaryCreate` = "audio.dictionary.create"
    case `videoLipsync` = "video.lipsync"
    case `videoTranslate` = "video.translate"
    case `avatarCreate` = "avatar.create"
    case `avatarVideoGenerate` = "avatar.video.generate"
}

public struct MediaCapabilityService: Codable, Sendable, Equatable {
    public var `capability`: MediaCapabilityServiceCapability
    public var `provider`: String
    public var `controls`: [PublicCatalogControl]
    public var `limits`: [PublicCatalogLimit]
    public init(`capability`: MediaCapabilityServiceCapability, `provider`: String, `controls`: [PublicCatalogControl], `limits`: [PublicCatalogLimit]) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`controls` = `controls`
        self.`limits` = `limits`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(MediaCapabilityServiceCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`controls` = try container.decode([PublicCatalogControl].self, forKey: WireKey("controls"))
        self.`limits` = try container.decode([PublicCatalogLimit].self, forKey: WireKey("limits"))
        let known = Set(["capability","provider","controls","limits"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaCapabilityService: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`limits`, forKey: WireKey("limits"))
    }
}

public enum MediaOperationState: String, Codable, Sendable, Equatable {
    case `queued` = "queued"
    case `running` = "running"
    case `succeeded` = "succeeded"
    case `failed` = "failed"
    case `cancelled` = "cancelled"
    case `uncertain` = "uncertain"
}

public enum MediaOperationCancellationState: String, Codable, Sendable, Equatable {
    case `notRequested` = "not_requested"
    case `requested` = "requested"
    case `confirmed` = "confirmed"
    case `unsupported` = "unsupported"
}

public struct MediaOperationOutputsItem: Codable, Sendable, Equatable {
    public var `assetId`: String
    public var `mimeType`: String
    public var `sizeBytes`: Int64
    public var `ordinal`: Int64
    public init(`assetId`: String, `mimeType`: String, `sizeBytes`: Int64, `ordinal`: Int64) {
        self.`assetId` = `assetId`
        self.`mimeType` = `mimeType`
        self.`sizeBytes` = `sizeBytes`
        self.`ordinal` = `ordinal`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`assetId` = try container.decode(String.self, forKey: WireKey("asset_id"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`sizeBytes` = try container.decode(Int64.self, forKey: WireKey("size_bytes"))
        self.`ordinal` = try container.decode(Int64.self, forKey: WireKey("ordinal"))
        let known = Set(["asset_id","mime_type","size_bytes","ordinal"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationOutputsItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`assetId`, forKey: WireKey("asset_id"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`sizeBytes`, forKey: WireKey("size_bytes"))
        try container.encode(`ordinal`, forKey: WireKey("ordinal"))
    }
}

public struct MediaOperationPartialOutputsItem: Codable, Sendable, Equatable {
    public var `assetId`: String
    public var `mimeType`: String
    public var `sizeBytes`: Int64
    public var `outputOrdinal`: Int64
    public var `partialOrdinal`: Int64
    public init(`assetId`: String, `mimeType`: String, `sizeBytes`: Int64, `outputOrdinal`: Int64, `partialOrdinal`: Int64) {
        self.`assetId` = `assetId`
        self.`mimeType` = `mimeType`
        self.`sizeBytes` = `sizeBytes`
        self.`outputOrdinal` = `outputOrdinal`
        self.`partialOrdinal` = `partialOrdinal`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`assetId` = try container.decode(String.self, forKey: WireKey("asset_id"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`sizeBytes` = try container.decode(Int64.self, forKey: WireKey("size_bytes"))
        self.`outputOrdinal` = try container.decode(Int64.self, forKey: WireKey("output_ordinal"))
        self.`partialOrdinal` = try container.decode(Int64.self, forKey: WireKey("partial_ordinal"))
        let known = Set(["asset_id","mime_type","size_bytes","output_ordinal","partial_ordinal"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationPartialOutputsItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`assetId`, forKey: WireKey("asset_id"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`sizeBytes`, forKey: WireKey("size_bytes"))
        try container.encode(`outputOrdinal`, forKey: WireKey("output_ordinal"))
        try container.encode(`partialOrdinal`, forKey: WireKey("partial_ordinal"))
    }
}

public enum MediaOperationErrorCode: String, Codable, Sendable, Equatable {
    case `providerError` = "provider_error"
    case `providerRateLimited` = "provider_rate_limited"
    case `imageModerationInput` = "image_moderation_input"
    case `imageModerationOutput` = "image_moderation_output"
    case `imageModerationBlocked` = "image_moderation_blocked"
    case `imageRequestInvalid` = "image_request_invalid"
    case `operationDeadlineExceeded` = "operation_deadline_exceeded"
    case `operationNotStarted` = "operation_not_started"
    case `providerOutcomeUnknown` = "provider_outcome_unknown"
    case `workerClaimLost` = "worker_claim_lost"
    case `workerShutdown` = "worker_shutdown"
    case `assetPublicationFailed` = "asset_publication_failed"
    case `providerResultInvalid` = "provider_result_invalid"
    case `mediaOperationUnavailable` = "media_operation_unavailable"
    case `usageJournalUnavailable` = "usage_journal_unavailable"
    case `dictatorSynthesisHiggsTts3ControlMalformed` = "dictator.synthesis.higgs_tts3.control_malformed"
    case `dictatorSynthesisHiggsTts3ControlUnknown` = "dictator.synthesis.higgs_tts3.control_unknown"
    case `dictatorSynthesisHiggsTts3ControlConflict` = "dictator.synthesis.higgs_tts3.control_conflict"
    case `dictatorSynthesisHiggsTts3ControlPlacement` = "dictator.synthesis.higgs_tts3.control_placement"
    case `dictatorSynthesisHiggsTts3ControlSpanTooLong` = "dictator.synthesis.higgs_tts3.control_span_too_long"
    case `dictatorSynthesisHiggsTts3ControlTokenUnsupported` = "dictator.synthesis.higgs_tts3.control_token_unsupported"
    case `dictatorSynthesisHiggsTts3ControlFormatUnsupported` = "dictator.synthesis.higgs_tts3.control_format_unsupported"
    case `dictatorSynthesisHiggsTts3SsmlUnsupported` = "dictator.synthesis.higgs_tts3.ssml_unsupported"
    case `dictatorSynthesisHiggsTts3LanguageUnsupported` = "dictator.synthesis.higgs_tts3.language_unsupported"
    case `dictatorSynthesisHiggsTts3ReferenceTextRequired` = "dictator.synthesis.higgs_tts3.reference_text_required"
    case `dictatorGrpcVoiceMissingText` = "dictator.grpc.voice.missing_text"
}

public enum MediaOperationErrorModerationCategoriesItem: String, Codable, Sendable, Equatable {
    case `violence` = "violence"
    case `sexual` = "sexual"
    case `selfHarm` = "self-harm"
    case `hate` = "hate"
    case `harassment` = "harassment"
    case `illicit` = "illicit"
}

public struct MediaOperationError: Codable, Sendable, Equatable {
    public var `code`: MediaOperationErrorCode
    public var `moderationCategories`: Presence<[MediaOperationErrorModerationCategoriesItem]>
    public init(`code`: MediaOperationErrorCode, `moderationCategories`: Presence<[MediaOperationErrorModerationCategoriesItem]> = .omitted) {
        self.`code` = `code`
        self.`moderationCategories` = `moderationCategories`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(MediaOperationErrorCode.self, forKey: WireKey("code"))
        self.`moderationCategories` = try container.presence([MediaOperationErrorModerationCategoriesItem].self, "moderation_categories", nullable: false)
        let known = Set(["code","moderation_categories"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encodePresence(`moderationCategories`, "moderation_categories", nullable: false)
    }
}

public struct MediaOperationCost: Codable, Sendable, Equatable {
    public var `available`: Bool
    public var `reason`: Presence<String>
    public init(`available`: Bool, `reason`: Presence<String> = .omitted) {
        self.`available` = `available`
        self.`reason` = `reason`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`available` = try container.decode(Bool.self, forKey: WireKey("available"))
        self.`reason` = try container.presence(String.self, "reason", nullable: false)
        let known = Set(["available","reason"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationCost: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`available`, forKey: WireKey("available"))
        try container.encodePresence(`reason`, "reason", nullable: false)
    }
}

public struct MediaOperation: Codable, Sendable, Equatable {
    public var `previousOperationId`: Presence<String>
    public var `operationId`: String
    public var `capability`: String
    public var `provider`: String
    public var `model`: Presence<String>
    public var `catalogRevision`: String
    public var `state`: MediaOperationState
    public var `cancellationState`: MediaOperationCancellationState
    public var `outputs`: [MediaOperationOutputsItem]
    public var `partialOutputs`: Presence<[MediaOperationPartialOutputsItem]>
    public var `error`: Presence<MediaOperationError>
    public var `cost`: MediaOperationCost
    public var `acceptedAt`: String
    public var `updatedAt`: String
    public var `deadlineAt`: String
    public init(`operationId`: String, `capability`: String, `provider`: String, `catalogRevision`: String, `state`: MediaOperationState, `cancellationState`: MediaOperationCancellationState, `outputs`: [MediaOperationOutputsItem], `cost`: MediaOperationCost, `acceptedAt`: String, `updatedAt`: String, `deadlineAt`: String, `previousOperationId`: Presence<String> = .omitted, `model`: Presence<String> = .omitted, `partialOutputs`: Presence<[MediaOperationPartialOutputsItem]> = .omitted, `error`: Presence<MediaOperationError> = .omitted) {
        self.`previousOperationId` = `previousOperationId`
        self.`operationId` = `operationId`
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`model` = `model`
        self.`catalogRevision` = `catalogRevision`
        self.`state` = `state`
        self.`cancellationState` = `cancellationState`
        self.`outputs` = `outputs`
        self.`partialOutputs` = `partialOutputs`
        self.`error` = `error`
        self.`cost` = `cost`
        self.`acceptedAt` = `acceptedAt`
        self.`updatedAt` = `updatedAt`
        self.`deadlineAt` = `deadlineAt`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`previousOperationId` = try container.presence(String.self, "previous_operation_id", nullable: false)
        self.`operationId` = try container.decode(String.self, forKey: WireKey("operation_id"))
        self.`capability` = try container.decode(String.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.presence(String.self, "model", nullable: false)
        self.`catalogRevision` = try container.decode(String.self, forKey: WireKey("catalog_revision"))
        self.`state` = try container.decode(MediaOperationState.self, forKey: WireKey("state"))
        self.`cancellationState` = try container.decode(MediaOperationCancellationState.self, forKey: WireKey("cancellation_state"))
        self.`outputs` = try container.decode([MediaOperationOutputsItem].self, forKey: WireKey("outputs"))
        self.`partialOutputs` = try container.presence([MediaOperationPartialOutputsItem].self, "partial_outputs", nullable: false)
        self.`error` = try container.presence(MediaOperationError.self, "error", nullable: false)
        self.`cost` = try container.decode(MediaOperationCost.self, forKey: WireKey("cost"))
        self.`acceptedAt` = try container.decode(String.self, forKey: WireKey("accepted_at"))
        self.`updatedAt` = try container.decode(String.self, forKey: WireKey("updated_at"))
        self.`deadlineAt` = try container.decode(String.self, forKey: WireKey("deadline_at"))
        let known = Set(["previous_operation_id","operation_id","capability","provider","model","catalog_revision","state","cancellation_state","outputs","partial_outputs","error","cost","accepted_at","updated_at","deadline_at"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperation: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`previousOperationId`, "previous_operation_id", nullable: false)
        try container.encode(`operationId`, forKey: WireKey("operation_id"))
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encodePresence(`model`, "model", nullable: false)
        try container.encode(`catalogRevision`, forKey: WireKey("catalog_revision"))
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`cancellationState`, forKey: WireKey("cancellation_state"))
        try container.encode(`outputs`, forKey: WireKey("outputs"))
        try container.encodePresence(`partialOutputs`, "partial_outputs", nullable: false)
        try container.encodePresence(`error`, "error", nullable: false)
        try container.encode(`cost`, forKey: WireKey("cost"))
        try container.encode(`acceptedAt`, forKey: WireKey("accepted_at"))
        try container.encode(`updatedAt`, forKey: WireKey("updated_at"))
        try container.encode(`deadlineAt`, forKey: WireKey("deadline_at"))
    }
}

public enum MediaOperationErrorEnvelopeErrorCode: String, Codable, Sendable, Equatable {
    case `mediaOperationInvalid` = "media_operation_invalid"
    case `mediaOperationUnavailable` = "media_operation_unavailable"
    case `mediaOperationNotFound` = "media_operation_not_found"
    case `mediaOperationIntentConflict` = "media_operation_intent_conflict"
    case `mediaOperationCapacityExceeded` = "media_operation_capacity_exceeded"
    case `mediaOperationStoreError` = "media_operation_store_error"
    case `insufficientFunds` = "insufficient_funds"
    case `financialAdmissionUnavailable` = "financial_admission_unavailable"
    case `hostedAuthorityDenied` = "hosted_authority_denied"
}

public enum MediaOperationErrorEnvelopeErrorProviderCode: String, Codable, Sendable, Equatable {
    case `dictatorSynthesisHiggsTts3ControlMalformed` = "dictator.synthesis.higgs_tts3.control_malformed"
    case `dictatorSynthesisHiggsTts3ControlUnknown` = "dictator.synthesis.higgs_tts3.control_unknown"
    case `dictatorSynthesisHiggsTts3ControlConflict` = "dictator.synthesis.higgs_tts3.control_conflict"
    case `dictatorSynthesisHiggsTts3ControlPlacement` = "dictator.synthesis.higgs_tts3.control_placement"
    case `dictatorSynthesisHiggsTts3ControlSpanTooLong` = "dictator.synthesis.higgs_tts3.control_span_too_long"
    case `dictatorSynthesisHiggsTts3ControlTokenUnsupported` = "dictator.synthesis.higgs_tts3.control_token_unsupported"
    case `dictatorSynthesisHiggsTts3ControlFormatUnsupported` = "dictator.synthesis.higgs_tts3.control_format_unsupported"
    case `dictatorSynthesisHiggsTts3SsmlUnsupported` = "dictator.synthesis.higgs_tts3.ssml_unsupported"
    case `dictatorSynthesisHiggsTts3LanguageUnsupported` = "dictator.synthesis.higgs_tts3.language_unsupported"
    case `dictatorSynthesisHiggsTts3ReferenceTextRequired` = "dictator.synthesis.higgs_tts3.reference_text_required"
    case `dictatorGrpcVoiceMissingText` = "dictator.grpc.voice.missing_text"
}

public struct MediaOperationErrorEnvelopeError: Codable, Sendable, Equatable {
    public var `code`: MediaOperationErrorEnvelopeErrorCode
    public var `providerCode`: Presence<MediaOperationErrorEnvelopeErrorProviderCode>
    public init(`code`: MediaOperationErrorEnvelopeErrorCode, `providerCode`: Presence<MediaOperationErrorEnvelopeErrorProviderCode> = .omitted) {
        self.`code` = `code`
        self.`providerCode` = `providerCode`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(MediaOperationErrorEnvelopeErrorCode.self, forKey: WireKey("code"))
        self.`providerCode` = try container.presence(MediaOperationErrorEnvelopeErrorProviderCode.self, "provider_code", nullable: false)
        let known = Set(["code","provider_code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationErrorEnvelopeError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encodePresence(`providerCode`, "provider_code", nullable: false)
    }
}

public struct MediaOperationErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: MediaOperationErrorEnvelopeError
    public init(`error`: MediaOperationErrorEnvelopeError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(MediaOperationErrorEnvelopeError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum MediaOperationExpiredState: String, Codable, Sendable, Equatable {
    case `succeeded` = "succeeded"
    case `failed` = "failed"
    case `cancelled` = "cancelled"
}

public enum MediaOperationExpiredErrorCode: String, Codable, Sendable, Equatable {
    case `mediaOperationExpired` = "media_operation_expired"
}

public struct MediaOperationExpiredError: Codable, Sendable, Equatable {
    public var `code`: MediaOperationExpiredErrorCode
    public init(`code`: MediaOperationExpiredErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(MediaOperationExpiredErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationExpiredError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct MediaOperationExpired: Codable, Sendable, Equatable {
    public var `operationId`: String
    public var `state`: MediaOperationExpiredState
    public var `error`: MediaOperationExpiredError
    public init(`operationId`: String, `state`: MediaOperationExpiredState, `error`: MediaOperationExpiredError) {
        self.`operationId` = `operationId`
        self.`state` = `state`
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`operationId` = try container.decode(String.self, forKey: WireKey("operation_id"))
        self.`state` = try container.decode(MediaOperationExpiredState.self, forKey: WireKey("state"))
        self.`error` = try container.decode(MediaOperationExpiredError.self, forKey: WireKey("error"))
        let known = Set(["operation_id","state","error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationExpired: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`operationId`, forKey: WireKey("operation_id"))
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public indirect enum MediaOperationRequest: Codable, Sendable, Equatable {
    case `videoLipSyncOperationRequest`(VideoLipSyncOperationRequest)
    case `videoTranslationOperationRequest`(VideoTranslationOperationRequest)
    case `avatarCreationOperationRequest`(AvatarCreationOperationRequest)
    case `avatarVideoOperationRequest`(AvatarVideoOperationRequest)
    case `imageGenerationOperationRequest`(ImageGenerationOperationRequest)
    case `imageEditingOperationRequest`(ImageEditingOperationRequest)
    case `videoGenerationOperationRequest`(VideoGenerationOperationRequest)
    case `dictatorTranscriptionOperationRequest`(DictatorTranscriptionOperationRequest)
    case `dictatorDiarizationOperationRequest`(DictatorDiarizationOperationRequest)
    case `dictatorAlignmentOperationRequest`(DictatorAlignmentOperationRequest)
    case `providerAlignmentOperationRequest`(ProviderAlignmentOperationRequest)
    case `providerDictionaryOperationRequest`(ProviderDictionaryOperationRequest)
    case `dictatorSubtitleOperationRequest`(DictatorSubtitleOperationRequest)
    case `providerSpeechConversionOperationRequest`(ProviderSpeechConversionOperationRequest)
    case `providerSpeechGenerationOperationRequest`(ProviderSpeechGenerationOperationRequest)
    case `dictatorSpeechGenerationOperationRequest`(DictatorSpeechGenerationOperationRequest)
    case `dictatorVoiceExtractionOperationRequest`(DictatorVoiceExtractionOperationRequest)
    public init(from decoder: any Decoder) throws {
        if let value = try? VideoLipSyncOperationRequest(from: decoder) { self = .`videoLipSyncOperationRequest`(value); return }
        if let value = try? VideoTranslationOperationRequest(from: decoder) { self = .`videoTranslationOperationRequest`(value); return }
        if let value = try? AvatarCreationOperationRequest(from: decoder) { self = .`avatarCreationOperationRequest`(value); return }
        if let value = try? AvatarVideoOperationRequest(from: decoder) { self = .`avatarVideoOperationRequest`(value); return }
        if let value = try? ImageGenerationOperationRequest(from: decoder) { self = .`imageGenerationOperationRequest`(value); return }
        if let value = try? ImageEditingOperationRequest(from: decoder) { self = .`imageEditingOperationRequest`(value); return }
        if let value = try? VideoGenerationOperationRequest(from: decoder) { self = .`videoGenerationOperationRequest`(value); return }
        if let value = try? DictatorTranscriptionOperationRequest(from: decoder) { self = .`dictatorTranscriptionOperationRequest`(value); return }
        if let value = try? DictatorDiarizationOperationRequest(from: decoder) { self = .`dictatorDiarizationOperationRequest`(value); return }
        if let value = try? DictatorAlignmentOperationRequest(from: decoder) { self = .`dictatorAlignmentOperationRequest`(value); return }
        if let value = try? ProviderAlignmentOperationRequest(from: decoder) { self = .`providerAlignmentOperationRequest`(value); return }
        if let value = try? ProviderDictionaryOperationRequest(from: decoder) { self = .`providerDictionaryOperationRequest`(value); return }
        if let value = try? DictatorSubtitleOperationRequest(from: decoder) { self = .`dictatorSubtitleOperationRequest`(value); return }
        if let value = try? ProviderSpeechConversionOperationRequest(from: decoder) { self = .`providerSpeechConversionOperationRequest`(value); return }
        if let value = try? ProviderSpeechGenerationOperationRequest(from: decoder) { self = .`providerSpeechGenerationOperationRequest`(value); return }
        if let value = try? DictatorSpeechGenerationOperationRequest(from: decoder) { self = .`dictatorSpeechGenerationOperationRequest`(value); return }
        if let value = try? DictatorVoiceExtractionOperationRequest(from: decoder) { self = .`dictatorVoiceExtractionOperationRequest`(value); return }
        throw SDKError.invalidResponse("MediaOperationRequest: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`videoLipSyncOperationRequest`(let value): try value.encode(to: encoder)
        case .`videoTranslationOperationRequest`(let value): try value.encode(to: encoder)
        case .`avatarCreationOperationRequest`(let value): try value.encode(to: encoder)
        case .`avatarVideoOperationRequest`(let value): try value.encode(to: encoder)
        case .`imageGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`imageEditingOperationRequest`(let value): try value.encode(to: encoder)
        case .`videoGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorTranscriptionOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorDiarizationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorAlignmentOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerAlignmentOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerDictionaryOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorSubtitleOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerSpeechConversionOperationRequest`(let value): try value.encode(to: encoder)
        case .`providerSpeechGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorSpeechGenerationOperationRequest`(let value): try value.encode(to: encoder)
        case .`dictatorVoiceExtractionOperationRequest`(let value): try value.encode(to: encoder)
        }
    }
}

public struct MediaOperationRequestBase: Codable, Sendable, Equatable {
    public var `capability`: String
    public var `provider`: String
    public var `model`: String
    public var `input`: [String: JSONValue]
    public var `controls`: [String: JSONValue]
    public init(`capability`: String, `provider`: String, `model`: String, `input`: [String: JSONValue], `controls`: [String: JSONValue]) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`model` = `model`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(String.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`input` = try container.decode([String: JSONValue].self, forKey: WireKey("input"))
        self.`controls` = try container.decode([String: JSONValue].self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","model","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaOperationRequestBase: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public enum MediaVoiceMode: String, Codable, Sendable, Equatable {
    case `preset` = "preset"
    case `extracted` = "extracted"
}

public struct MediaVoice: Codable, Sendable, Equatable {
    public var `voiceId`: String
    public var `provider`: String
    public var `mode`: MediaVoiceMode
    public var `language`: Nullable<String>
    public var `displayName`: String
    public var `default`: Bool
    public var `sampleRates`: [Int64]
    public var `defaultSampleRate`: Nullable<Int64>
    public var `compatibleModels`: Presence<[String]>
    public var `description`: Nullable<String>
    public var `category`: Nullable<String>
    public var `labels`: [String: String]
    public var `highQualityBaseModelIds`: [String]
    public var `verifiedLanguages`: [MediaVoiceLanguage]
    public var `preview`: Nullable<String>
    public init(`voiceId`: String, `provider`: String, `mode`: MediaVoiceMode, `language`: Nullable<String>, `displayName`: String, `default`: Bool, `sampleRates`: [Int64], `defaultSampleRate`: Nullable<Int64>, `description`: Nullable<String>, `category`: Nullable<String>, `labels`: [String: String], `highQualityBaseModelIds`: [String], `verifiedLanguages`: [MediaVoiceLanguage], `preview`: Nullable<String>, `compatibleModels`: Presence<[String]> = .omitted) {
        self.`voiceId` = `voiceId`
        self.`provider` = `provider`
        self.`mode` = `mode`
        self.`language` = `language`
        self.`displayName` = `displayName`
        self.`default` = `default`
        self.`sampleRates` = `sampleRates`
        self.`defaultSampleRate` = `defaultSampleRate`
        self.`compatibleModels` = `compatibleModels`
        self.`description` = `description`
        self.`category` = `category`
        self.`labels` = `labels`
        self.`highQualityBaseModelIds` = `highQualityBaseModelIds`
        self.`verifiedLanguages` = `verifiedLanguages`
        self.`preview` = `preview`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`voiceId` = try container.decode(String.self, forKey: WireKey("voice_id"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`mode` = try container.decode(MediaVoiceMode.self, forKey: WireKey("mode"))
        self.`language` = try container.decode(Nullable<String>.self, forKey: WireKey("language"))
        self.`displayName` = try container.decode(String.self, forKey: WireKey("display_name"))
        self.`default` = try container.decode(Bool.self, forKey: WireKey("default"))
        self.`sampleRates` = try container.decode([Int64].self, forKey: WireKey("sample_rates"))
        self.`defaultSampleRate` = try container.decode(Nullable<Int64>.self, forKey: WireKey("default_sample_rate"))
        self.`compatibleModels` = try container.presence([String].self, "compatible_models", nullable: false)
        self.`description` = try container.decode(Nullable<String>.self, forKey: WireKey("description"))
        self.`category` = try container.decode(Nullable<String>.self, forKey: WireKey("category"))
        self.`labels` = try container.decode([String: String].self, forKey: WireKey("labels"))
        self.`highQualityBaseModelIds` = try container.decode([String].self, forKey: WireKey("high_quality_base_model_ids"))
        self.`verifiedLanguages` = try container.decode([MediaVoiceLanguage].self, forKey: WireKey("verified_languages"))
        self.`preview` = try container.decode(Nullable<String>.self, forKey: WireKey("preview"))
        let known = Set(["voice_id","provider","mode","language","display_name","default","sample_rates","default_sample_rate","compatible_models","description","category","labels","high_quality_base_model_ids","verified_languages","preview"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaVoice: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`voiceId`, forKey: WireKey("voice_id"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`mode`, forKey: WireKey("mode"))
        try container.encode(`language`, forKey: WireKey("language"))
        try container.encode(`displayName`, forKey: WireKey("display_name"))
        try container.encode(`default`, forKey: WireKey("default"))
        try container.encode(`sampleRates`, forKey: WireKey("sample_rates"))
        try container.encode(`defaultSampleRate`, forKey: WireKey("default_sample_rate"))
        try container.encodePresence(`compatibleModels`, "compatible_models", nullable: false)
        try container.encode(`description`, forKey: WireKey("description"))
        try container.encode(`category`, forKey: WireKey("category"))
        try container.encode(`labels`, forKey: WireKey("labels"))
        try container.encode(`highQualityBaseModelIds`, forKey: WireKey("high_quality_base_model_ids"))
        try container.encode(`verifiedLanguages`, forKey: WireKey("verified_languages"))
        try container.encode(`preview`, forKey: WireKey("preview"))
    }
}

public struct MediaVoiceCollection: Codable, Sendable, Equatable {
    public var `voices`: [MediaVoice]
    public var `hasMore`: Bool
    public var `totalCount`: Nullable<Int64>
    public var `nextCursor`: Nullable<String>
    public init(`voices`: [MediaVoice], `hasMore`: Bool, `totalCount`: Nullable<Int64>, `nextCursor`: Nullable<String>) {
        self.`voices` = `voices`
        self.`hasMore` = `hasMore`
        self.`totalCount` = `totalCount`
        self.`nextCursor` = `nextCursor`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`voices` = try container.decode([MediaVoice].self, forKey: WireKey("voices"))
        self.`hasMore` = try container.decode(Bool.self, forKey: WireKey("has_more"))
        self.`totalCount` = try container.decode(Nullable<Int64>.self, forKey: WireKey("total_count"))
        self.`nextCursor` = try container.decode(Nullable<String>.self, forKey: WireKey("next_cursor"))
        let known = Set(["voices","has_more","total_count","next_cursor"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaVoiceCollection: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`voices`, forKey: WireKey("voices"))
        try container.encode(`hasMore`, forKey: WireKey("has_more"))
        try container.encode(`totalCount`, forKey: WireKey("total_count"))
        try container.encode(`nextCursor`, forKey: WireKey("next_cursor"))
    }
}

public enum MediaVoiceErrorEnvelopeErrorCode: String, Codable, Sendable, Equatable {
    case `mediaVoiceInvalid` = "media_voice_invalid"
    case `mediaVoiceNotFound` = "media_voice_not_found"
    case `mediaVoiceProviderError` = "media_voice_provider_error"
    case `mediaVoiceProviderRefused` = "media_voice_provider_refused"
    case `mediaVoiceStoreError` = "media_voice_store_error"
}

public struct MediaVoiceErrorEnvelopeError: Codable, Sendable, Equatable {
    public var `code`: MediaVoiceErrorEnvelopeErrorCode
    public init(`code`: MediaVoiceErrorEnvelopeErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(MediaVoiceErrorEnvelopeErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaVoiceErrorEnvelopeError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct MediaVoiceErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: MediaVoiceErrorEnvelopeError
    public init(`error`: MediaVoiceErrorEnvelopeError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(MediaVoiceErrorEnvelopeError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaVoiceErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public struct MediaVoiceLanguage: Codable, Sendable, Equatable {
    public var `language`: String
    public var `modelId`: String
    public var `accent`: Nullable<String>
    public var `locale`: Nullable<String>
    public var `preview`: Nullable<String>
    public init(`language`: String, `modelId`: String, `accent`: Nullable<String>, `locale`: Nullable<String>, `preview`: Nullable<String>) {
        self.`language` = `language`
        self.`modelId` = `modelId`
        self.`accent` = `accent`
        self.`locale` = `locale`
        self.`preview` = `preview`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`language` = try container.decode(String.self, forKey: WireKey("language"))
        self.`modelId` = try container.decode(String.self, forKey: WireKey("model_id"))
        self.`accent` = try container.decode(Nullable<String>.self, forKey: WireKey("accent"))
        self.`locale` = try container.decode(Nullable<String>.self, forKey: WireKey("locale"))
        self.`preview` = try container.decode(Nullable<String>.self, forKey: WireKey("preview"))
        let known = Set(["language","model_id","accent","locale","preview"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("MediaVoiceLanguage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`language`, forKey: WireKey("language"))
        try container.encode(`modelId`, forKey: WireKey("model_id"))
        try container.encode(`accent`, forKey: WireKey("accent"))
        try container.encode(`locale`, forKey: WireKey("locale"))
        try container.encode(`preview`, forKey: WireKey("preview"))
    }
}

public indirect enum MessageAttachment: Codable, Sendable, Equatable {
    case `imageMessageAttachment`(ImageMessageAttachment)
    case `audioMessageAttachment`(AudioMessageAttachment)
    case `imageAssetMessageAttachment`(ImageAssetMessageAttachment)
    case `audioAssetMessageAttachment`(AudioAssetMessageAttachment)
    public init(from decoder: any Decoder) throws {
        if let value = try? ImageMessageAttachment(from: decoder) { self = .`imageMessageAttachment`(value); return }
        if let value = try? AudioMessageAttachment(from: decoder) { self = .`audioMessageAttachment`(value); return }
        if let value = try? ImageAssetMessageAttachment(from: decoder) { self = .`imageAssetMessageAttachment`(value); return }
        if let value = try? AudioAssetMessageAttachment(from: decoder) { self = .`audioAssetMessageAttachment`(value); return }
        throw SDKError.invalidResponse("MessageAttachment: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`imageMessageAttachment`(let value): try value.encode(to: encoder)
        case .`audioMessageAttachment`(let value): try value.encode(to: encoder)
        case .`imageAssetMessageAttachment`(let value): try value.encode(to: encoder)
        case .`audioAssetMessageAttachment`(let value): try value.encode(to: encoder)
        }
    }
}

public enum NativeToolResultType: String, Codable, Sendable, Equatable {
    case `toolCalls` = "tool_calls"
}

public struct NativeToolResult: Codable, Sendable, Equatable {
    public var `type`: NativeToolResultType
    public var `text`: String
    public var `toolCalls`: [ClientFunctionCall]
    public var `usage`: Nullable<TokenUsage>
    public init(`type`: NativeToolResultType, `text`: String, `toolCalls`: [ClientFunctionCall], `usage`: Nullable<TokenUsage>) {
        self.`type` = `type`
        self.`text` = `text`
        self.`toolCalls` = `toolCalls`
        self.`usage` = `usage`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(NativeToolResultType.self, forKey: WireKey("type"))
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        self.`toolCalls` = try container.decode([ClientFunctionCall].self, forKey: WireKey("tool_calls"))
        self.`usage` = try container.decode(Nullable<TokenUsage>.self, forKey: WireKey("usage"))
        let known = Set(["type","text","tool_calls","usage"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("NativeToolResult: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`text`, forKey: WireKey("text"))
        try container.encode(`toolCalls`, forKey: WireKey("tool_calls"))
        try container.encode(`usage`, forKey: WireKey("usage"))
    }
}

public enum OpenAIChatChunkObject: String, Codable, Sendable, Equatable {
    case `chatCompletionChunk` = "chat.completion.chunk"
}

public enum OpenAIChatChunkChoicesItemDeltaRole: String, Codable, Sendable, Equatable {
    case `assistant` = "assistant"
}

public enum OpenAIChatChunkChoicesItemDeltaToolCallsItemType: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIChatChunkChoicesItemDeltaToolCallsItemFunction: Codable, Sendable, Equatable {
    public var `name`: String
    public var `arguments`: String
    public init(`name`: String, `arguments`: String) {
        self.`name` = `name`
        self.`arguments` = `arguments`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        let known = Set(["name","arguments"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatChunkChoicesItemDeltaToolCallsItemFunction: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
    }
}

public struct OpenAIChatChunkChoicesItemDeltaToolCallsItem: Codable, Sendable, Equatable {
    public var `index`: Int64
    public var `id`: String
    public var `type`: OpenAIChatChunkChoicesItemDeltaToolCallsItemType
    public var `function`: OpenAIChatChunkChoicesItemDeltaToolCallsItemFunction
    public init(`index`: Int64, `id`: String, `type`: OpenAIChatChunkChoicesItemDeltaToolCallsItemType, `function`: OpenAIChatChunkChoicesItemDeltaToolCallsItemFunction) {
        self.`index` = `index`
        self.`id` = `id`
        self.`type` = `type`
        self.`function` = `function`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`index` = try container.decode(Int64.self, forKey: WireKey("index"))
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`type` = try container.decode(OpenAIChatChunkChoicesItemDeltaToolCallsItemType.self, forKey: WireKey("type"))
        self.`function` = try container.decode(OpenAIChatChunkChoicesItemDeltaToolCallsItemFunction.self, forKey: WireKey("function"))
        let known = Set(["index","id","type","function"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatChunkChoicesItemDeltaToolCallsItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`index`, forKey: WireKey("index"))
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`function`, forKey: WireKey("function"))
    }
}

public struct OpenAIChatChunkChoicesItemDelta: Codable, Sendable, Equatable {
    public var `role`: Presence<OpenAIChatChunkChoicesItemDeltaRole>
    public var `content`: Presence<String>
    public var `toolCalls`: Presence<[OpenAIChatChunkChoicesItemDeltaToolCallsItem]>
    public init(`role`: Presence<OpenAIChatChunkChoicesItemDeltaRole> = .omitted, `content`: Presence<String> = .omitted, `toolCalls`: Presence<[OpenAIChatChunkChoicesItemDeltaToolCallsItem]> = .omitted) {
        self.`role` = `role`
        self.`content` = `content`
        self.`toolCalls` = `toolCalls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`role` = try container.presence(OpenAIChatChunkChoicesItemDeltaRole.self, "role", nullable: false)
        self.`content` = try container.presence(String.self, "content", nullable: false)
        self.`toolCalls` = try container.presence([OpenAIChatChunkChoicesItemDeltaToolCallsItem].self, "tool_calls", nullable: false)
        let known = Set(["role","content","tool_calls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatChunkChoicesItemDelta: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`role`, "role", nullable: false)
        try container.encodePresence(`content`, "content", nullable: false)
        try container.encodePresence(`toolCalls`, "tool_calls", nullable: false)
    }
}

public enum OpenAIChatChunkChoicesItemFinishReason: String, Codable, Sendable, Equatable {
    case `stop` = "stop"
    case `toolCalls` = "tool_calls"
}

public struct OpenAIChatChunkChoicesItem: Codable, Sendable, Equatable {
    public var `index`: Int64
    public var `delta`: OpenAIChatChunkChoicesItemDelta
    public var `finishReason`: Nullable<OpenAIChatChunkChoicesItemFinishReason>
    public var `logprobs`: Nullable<JSONNull>
    public init(`index`: Int64, `delta`: OpenAIChatChunkChoicesItemDelta, `finishReason`: Nullable<OpenAIChatChunkChoicesItemFinishReason>, `logprobs`: Nullable<JSONNull>) {
        self.`index` = `index`
        self.`delta` = `delta`
        self.`finishReason` = `finishReason`
        self.`logprobs` = `logprobs`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`index` = try container.decode(Int64.self, forKey: WireKey("index"))
        self.`delta` = try container.decode(OpenAIChatChunkChoicesItemDelta.self, forKey: WireKey("delta"))
        self.`finishReason` = try container.decode(Nullable<OpenAIChatChunkChoicesItemFinishReason>.self, forKey: WireKey("finish_reason"))
        self.`logprobs` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("logprobs"))
        let known = Set(["index","delta","finish_reason","logprobs"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatChunkChoicesItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`index`, forKey: WireKey("index"))
        try container.encode(`delta`, forKey: WireKey("delta"))
        try container.encode(`finishReason`, forKey: WireKey("finish_reason"))
        try container.encode(`logprobs`, forKey: WireKey("logprobs"))
    }
}

public struct OpenAIChatChunk: Codable, Sendable, Equatable {
    public var `id`: String
    public var `object`: OpenAIChatChunkObject
    public var `created`: Int64
    public var `model`: String
    public var `choices`: [OpenAIChatChunkChoicesItem]
    public var `usage`: Nullable<OpenAIChatUsage>
    public init(`id`: String, `object`: OpenAIChatChunkObject, `created`: Int64, `model`: String, `choices`: [OpenAIChatChunkChoicesItem], `usage`: Nullable<OpenAIChatUsage>) {
        self.`id` = `id`
        self.`object` = `object`
        self.`created` = `created`
        self.`model` = `model`
        self.`choices` = `choices`
        self.`usage` = `usage`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`object` = try container.decode(OpenAIChatChunkObject.self, forKey: WireKey("object"))
        self.`created` = try container.decode(Int64.self, forKey: WireKey("created"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`choices` = try container.decode([OpenAIChatChunkChoicesItem].self, forKey: WireKey("choices"))
        self.`usage` = try container.decode(Nullable<OpenAIChatUsage>.self, forKey: WireKey("usage"))
        let known = Set(["id","object","created","model","choices","usage"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatChunk: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`object`, forKey: WireKey("object"))
        try container.encode(`created`, forKey: WireKey("created"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`choices`, forKey: WireKey("choices"))
        try container.encode(`usage`, forKey: WireKey("usage"))
    }
}

public enum OpenAIChatCompletionObject: String, Codable, Sendable, Equatable {
    case `chatCompletion` = "chat.completion"
}

public enum OpenAIChatCompletionChoicesItemFinishReason: String, Codable, Sendable, Equatable {
    case `stop` = "stop"
    case `toolCalls` = "tool_calls"
}

public struct OpenAIChatCompletionChoicesItem: Codable, Sendable, Equatable {
    public var `index`: Int64
    public var `message`: OpenAIChatMessage
    public var `finishReason`: OpenAIChatCompletionChoicesItemFinishReason
    public var `logprobs`: Nullable<JSONNull>
    public init(`index`: Int64, `message`: OpenAIChatMessage, `finishReason`: OpenAIChatCompletionChoicesItemFinishReason, `logprobs`: Nullable<JSONNull>) {
        self.`index` = `index`
        self.`message` = `message`
        self.`finishReason` = `finishReason`
        self.`logprobs` = `logprobs`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`index` = try container.decode(Int64.self, forKey: WireKey("index"))
        self.`message` = try container.decode(OpenAIChatMessage.self, forKey: WireKey("message"))
        self.`finishReason` = try container.decode(OpenAIChatCompletionChoicesItemFinishReason.self, forKey: WireKey("finish_reason"))
        self.`logprobs` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("logprobs"))
        let known = Set(["index","message","finish_reason","logprobs"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatCompletionChoicesItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`index`, forKey: WireKey("index"))
        try container.encode(`message`, forKey: WireKey("message"))
        try container.encode(`finishReason`, forKey: WireKey("finish_reason"))
        try container.encode(`logprobs`, forKey: WireKey("logprobs"))
    }
}

public struct OpenAIChatCompletion: Codable, Sendable, Equatable {
    public var `id`: String
    public var `object`: OpenAIChatCompletionObject
    public var `created`: Int64
    public var `model`: String
    public var `choices`: [OpenAIChatCompletionChoicesItem]
    public var `usage`: Nullable<OpenAIChatUsage>
    public init(`id`: String, `object`: OpenAIChatCompletionObject, `created`: Int64, `model`: String, `choices`: [OpenAIChatCompletionChoicesItem], `usage`: Nullable<OpenAIChatUsage>) {
        self.`id` = `id`
        self.`object` = `object`
        self.`created` = `created`
        self.`model` = `model`
        self.`choices` = `choices`
        self.`usage` = `usage`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`object` = try container.decode(OpenAIChatCompletionObject.self, forKey: WireKey("object"))
        self.`created` = try container.decode(Int64.self, forKey: WireKey("created"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`choices` = try container.decode([OpenAIChatCompletionChoicesItem].self, forKey: WireKey("choices"))
        self.`usage` = try container.decode(Nullable<OpenAIChatUsage>.self, forKey: WireKey("usage"))
        let known = Set(["id","object","created","model","choices","usage"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatCompletion: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`object`, forKey: WireKey("object"))
        try container.encode(`created`, forKey: WireKey("created"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`choices`, forKey: WireKey("choices"))
        try container.encode(`usage`, forKey: WireKey("usage"))
    }
}

public enum OpenAIChatContentVariant2ItemType: String, Codable, Sendable, Equatable {
    case `text` = "text"
}

public struct OpenAIChatContentVariant2Item: Codable, Sendable, Equatable {
    public var `type`: OpenAIChatContentVariant2ItemType
    public var `text`: String
    public var `annotations`: Presence<[JSONValue]>
    public var `logprobs`: Presence<[JSONValue]>
    public init(`type`: OpenAIChatContentVariant2ItemType, `text`: String, `annotations`: Presence<[JSONValue]> = .omitted, `logprobs`: Presence<[JSONValue]> = .omitted) {
        self.`type` = `type`
        self.`text` = `text`
        self.`annotations` = `annotations`
        self.`logprobs` = `logprobs`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIChatContentVariant2ItemType.self, forKey: WireKey("type"))
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        self.`annotations` = try container.presence([JSONValue].self, "annotations", nullable: false)
        self.`logprobs` = try container.presence([JSONValue].self, "logprobs", nullable: false)
        let known = Set(["type","text","annotations","logprobs"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatContentVariant2Item: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`text`, forKey: WireKey("text"))
        try container.encodePresence(`annotations`, "annotations", nullable: false)
        try container.encodePresence(`logprobs`, "logprobs", nullable: false)
    }
}

public indirect enum OpenAIChatContent: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([OpenAIChatContentVariant2Item])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [OpenAIChatContentVariant2Item](from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIChatContent: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIChatFunctionCallType: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIChatFunctionCallFunction: Codable, Sendable, Equatable {
    public var `name`: String
    public var `arguments`: String
    public init(`name`: String, `arguments`: String) {
        self.`name` = `name`
        self.`arguments` = `arguments`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        let known = Set(["name","arguments"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatFunctionCallFunction: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
    }
}

public struct OpenAIChatFunctionCall: Codable, Sendable, Equatable {
    public var `id`: String
    public var `type`: OpenAIChatFunctionCallType
    public var `function`: OpenAIChatFunctionCallFunction
    public init(`id`: String, `type`: OpenAIChatFunctionCallType, `function`: OpenAIChatFunctionCallFunction) {
        self.`id` = `id`
        self.`type` = `type`
        self.`function` = `function`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`type` = try container.decode(OpenAIChatFunctionCallType.self, forKey: WireKey("type"))
        self.`function` = try container.decode(OpenAIChatFunctionCallFunction.self, forKey: WireKey("function"))
        let known = Set(["id","type","function"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatFunctionCall: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`function`, forKey: WireKey("function"))
    }
}

public enum OpenAIChatMessageRole: String, Codable, Sendable, Equatable {
    case `system` = "system"
    case `developer` = "developer"
    case `user` = "user"
    case `assistant` = "assistant"
    case `tool` = "tool"
}

public struct OpenAIChatMessage: Codable, Sendable, Equatable {
    public var `role`: OpenAIChatMessageRole
    public var `content`: Presence<OpenAIChatContent>
    public var `toolCalls`: Presence<[OpenAIChatFunctionCall]>
    public var `toolCallId`: Presence<String>
    public var `refusal`: Presence<JSONNull>
    public init(`role`: OpenAIChatMessageRole, `content`: Presence<OpenAIChatContent> = .omitted, `toolCalls`: Presence<[OpenAIChatFunctionCall]> = .omitted, `toolCallId`: Presence<String> = .omitted, `refusal`: Presence<JSONNull> = .omitted) {
        self.`role` = `role`
        self.`content` = `content`
        self.`toolCalls` = `toolCalls`
        self.`toolCallId` = `toolCallId`
        self.`refusal` = `refusal`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`role` = try container.decode(OpenAIChatMessageRole.self, forKey: WireKey("role"))
        self.`content` = try container.presence(OpenAIChatContent.self, "content", nullable: true)
        self.`toolCalls` = try container.presence([OpenAIChatFunctionCall].self, "tool_calls", nullable: false)
        self.`toolCallId` = try container.presence(String.self, "tool_call_id", nullable: false)
        self.`refusal` = try container.presence(JSONNull.self, "refusal", nullable: true)
        let known = Set(["role","content","tool_calls","tool_call_id","refusal"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatMessage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encodePresence(`content`, "content", nullable: true)
        try container.encodePresence(`toolCalls`, "tool_calls", nullable: false)
        try container.encodePresence(`toolCallId`, "tool_call_id", nullable: false)
        try container.encodePresence(`refusal`, "refusal", nullable: true)
    }
}

public enum OpenAIChatRequestToolChoiceVariant1: String, Codable, Sendable, Equatable {
    case `auto` = "auto"
    case `none` = "none"
    case `required` = "required"
}

public enum OpenAIChatRequestToolChoiceVariant2Type: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIChatRequestToolChoiceVariant2Function: Codable, Sendable, Equatable {
    public var `name`: String
    public init(`name`: String) {
        self.`name` = `name`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        let known = Set(["name"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatRequestToolChoiceVariant2Function: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
    }
}

public struct OpenAIChatRequestToolChoiceVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIChatRequestToolChoiceVariant2Type
    public var `function`: OpenAIChatRequestToolChoiceVariant2Function
    public init(`type`: OpenAIChatRequestToolChoiceVariant2Type, `function`: OpenAIChatRequestToolChoiceVariant2Function) {
        self.`type` = `type`
        self.`function` = `function`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIChatRequestToolChoiceVariant2Type.self, forKey: WireKey("type"))
        self.`function` = try container.decode(OpenAIChatRequestToolChoiceVariant2Function.self, forKey: WireKey("function"))
        let known = Set(["type","function"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatRequestToolChoiceVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`function`, forKey: WireKey("function"))
    }
}

public indirect enum OpenAIChatRequestToolChoice: Codable, Sendable, Equatable {
    case `variant1`(OpenAIChatRequestToolChoiceVariant1)
    case `variant2`(OpenAIChatRequestToolChoiceVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIChatRequestToolChoiceVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIChatRequestToolChoiceVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIChatRequestToolChoice: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct OpenAIChatRequestStreamOptions: Codable, Sendable, Equatable {
    public var `includeUsage`: Presence<Bool>
    public init(`includeUsage`: Presence<Bool> = .omitted) {
        self.`includeUsage` = `includeUsage`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`includeUsage` = try container.presence(Bool.self, "include_usage", nullable: false)
        let known = Set(["include_usage"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatRequestStreamOptions: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`includeUsage`, "include_usage", nullable: false)
    }
}

public enum OpenAIChatRequestResponseFormatVariant1Type: String, Codable, Sendable, Equatable {
    case `text` = "text"
}

public struct OpenAIChatRequestResponseFormatVariant1: Codable, Sendable, Equatable {
    public var `type`: OpenAIChatRequestResponseFormatVariant1Type
    public init(`type`: OpenAIChatRequestResponseFormatVariant1Type) {
        self.`type` = `type`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIChatRequestResponseFormatVariant1Type.self, forKey: WireKey("type"))
        let known = Set(["type"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatRequestResponseFormatVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
    }
}

public enum OpenAIChatRequestResponseFormatVariant2Type: String, Codable, Sendable, Equatable {
    case `jsonSchema` = "json_schema"
}

public struct OpenAIChatRequestResponseFormatVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIChatRequestResponseFormatVariant2Type
    public var `jsonSchema`: OpenAIJSONSchema
    public init(`type`: OpenAIChatRequestResponseFormatVariant2Type, `jsonSchema`: OpenAIJSONSchema) {
        self.`type` = `type`
        self.`jsonSchema` = `jsonSchema`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIChatRequestResponseFormatVariant2Type.self, forKey: WireKey("type"))
        self.`jsonSchema` = try container.decode(OpenAIJSONSchema.self, forKey: WireKey("json_schema"))
        let known = Set(["type","json_schema"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatRequestResponseFormatVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`jsonSchema`, forKey: WireKey("json_schema"))
    }
}

public indirect enum OpenAIChatRequestResponseFormat: Codable, Sendable, Equatable {
    case `variant1`(OpenAIChatRequestResponseFormatVariant1)
    case `variant2`(OpenAIChatRequestResponseFormatVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIChatRequestResponseFormatVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIChatRequestResponseFormatVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIChatRequestResponseFormat: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct OpenAIChatRequest: Codable, Sendable, Equatable {
    public var `model`: String
    public var `messages`: [OpenAIChatMessage]
    public var `maxTokens`: Presence<Int64>
    public var `maxCompletionTokens`: Presence<Int64>
    public var `reasoningEffort`: Presence<String>
    public var `tools`: Presence<[OpenAIChatTool]>
    public var `toolChoice`: Presence<OpenAIChatRequestToolChoice>
    public var `parallelToolCalls`: Presence<Bool>
    public var `stream`: Presence<Bool>
    public var `streamOptions`: Presence<OpenAIChatRequestStreamOptions>
    public var `store`: Presence<Bool>
    public var `responseFormat`: Presence<OpenAIChatRequestResponseFormat>
    public init(`model`: String, `messages`: [OpenAIChatMessage], `maxTokens`: Presence<Int64> = .omitted, `maxCompletionTokens`: Presence<Int64> = .omitted, `reasoningEffort`: Presence<String> = .omitted, `tools`: Presence<[OpenAIChatTool]> = .omitted, `toolChoice`: Presence<OpenAIChatRequestToolChoice> = .omitted, `parallelToolCalls`: Presence<Bool> = .omitted, `stream`: Presence<Bool> = .omitted, `streamOptions`: Presence<OpenAIChatRequestStreamOptions> = .omitted, `store`: Presence<Bool> = .omitted, `responseFormat`: Presence<OpenAIChatRequestResponseFormat> = .omitted) {
        self.`model` = `model`
        self.`messages` = `messages`
        self.`maxTokens` = `maxTokens`
        self.`maxCompletionTokens` = `maxCompletionTokens`
        self.`reasoningEffort` = `reasoningEffort`
        self.`tools` = `tools`
        self.`toolChoice` = `toolChoice`
        self.`parallelToolCalls` = `parallelToolCalls`
        self.`stream` = `stream`
        self.`streamOptions` = `streamOptions`
        self.`store` = `store`
        self.`responseFormat` = `responseFormat`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`messages` = try container.decode([OpenAIChatMessage].self, forKey: WireKey("messages"))
        self.`maxTokens` = try container.presence(Int64.self, "max_tokens", nullable: false)
        self.`maxCompletionTokens` = try container.presence(Int64.self, "max_completion_tokens", nullable: false)
        self.`reasoningEffort` = try container.presence(String.self, "reasoning_effort", nullable: false)
        self.`tools` = try container.presence([OpenAIChatTool].self, "tools", nullable: false)
        self.`toolChoice` = try container.presence(OpenAIChatRequestToolChoice.self, "tool_choice", nullable: false)
        self.`parallelToolCalls` = try container.presence(Bool.self, "parallel_tool_calls", nullable: false)
        self.`stream` = try container.presence(Bool.self, "stream", nullable: false)
        self.`streamOptions` = try container.presence(OpenAIChatRequestStreamOptions.self, "stream_options", nullable: false)
        self.`store` = try container.presence(Bool.self, "store", nullable: false)
        self.`responseFormat` = try container.presence(OpenAIChatRequestResponseFormat.self, "response_format", nullable: false)
        let known = Set(["model","messages","max_tokens","max_completion_tokens","reasoning_effort","tools","tool_choice","parallel_tool_calls","stream","stream_options","store","response_format"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`messages`, forKey: WireKey("messages"))
        try container.encodePresence(`maxTokens`, "max_tokens", nullable: false)
        try container.encodePresence(`maxCompletionTokens`, "max_completion_tokens", nullable: false)
        try container.encodePresence(`reasoningEffort`, "reasoning_effort", nullable: false)
        try container.encodePresence(`tools`, "tools", nullable: false)
        try container.encodePresence(`toolChoice`, "tool_choice", nullable: false)
        try container.encodePresence(`parallelToolCalls`, "parallel_tool_calls", nullable: false)
        try container.encodePresence(`stream`, "stream", nullable: false)
        try container.encodePresence(`streamOptions`, "stream_options", nullable: false)
        try container.encodePresence(`store`, "store", nullable: false)
        try container.encodePresence(`responseFormat`, "response_format", nullable: false)
    }
}

public enum OpenAIChatToolType: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIChatTool: Codable, Sendable, Equatable {
    public var `type`: OpenAIChatToolType
    public var `function`: ClientFunction
    public init(`type`: OpenAIChatToolType, `function`: ClientFunction) {
        self.`type` = `type`
        self.`function` = `function`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIChatToolType.self, forKey: WireKey("type"))
        self.`function` = try container.decode(ClientFunction.self, forKey: WireKey("function"))
        let known = Set(["type","function"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatTool: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`function`, forKey: WireKey("function"))
    }
}

public struct OpenAIChatUsage: Codable, Sendable, Equatable {
    public var `promptTokens`: Int64
    public var `completionTokens`: Int64
    public var `totalTokens`: Int64
    public init(`promptTokens`: Int64, `completionTokens`: Int64, `totalTokens`: Int64) {
        self.`promptTokens` = `promptTokens`
        self.`completionTokens` = `completionTokens`
        self.`totalTokens` = `totalTokens`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`promptTokens` = try container.decode(Int64.self, forKey: WireKey("prompt_tokens"))
        self.`completionTokens` = try container.decode(Int64.self, forKey: WireKey("completion_tokens"))
        self.`totalTokens` = try container.decode(Int64.self, forKey: WireKey("total_tokens"))
        let known = Set(["prompt_tokens","completion_tokens","total_tokens"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIChatUsage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`promptTokens`, forKey: WireKey("prompt_tokens"))
        try container.encode(`completionTokens`, forKey: WireKey("completion_tokens"))
        try container.encode(`totalTokens`, forKey: WireKey("total_tokens"))
    }
}

public enum OpenAIErrorErrorType: String, Codable, Sendable, Equatable {
    case `invalidRequestError` = "invalid_request_error"
    case `authenticationError` = "authentication_error"
    case `rateLimitError` = "rate_limit_error"
    case `serverError` = "server_error"
}

public struct OpenAIErrorError: Codable, Sendable, Equatable {
    public var `message`: String
    public var `type`: OpenAIErrorErrorType
    public var `param`: Nullable<String>
    public var `code`: String
    public var `requestId`: String
    public init(`message`: String, `type`: OpenAIErrorErrorType, `param`: Nullable<String>, `code`: String, `requestId`: String) {
        self.`message` = `message`
        self.`type` = `type`
        self.`param` = `param`
        self.`code` = `code`
        self.`requestId` = `requestId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`message` = try container.decode(String.self, forKey: WireKey("message"))
        self.`type` = try container.decode(OpenAIErrorErrorType.self, forKey: WireKey("type"))
        self.`param` = try container.decode(Nullable<String>.self, forKey: WireKey("param"))
        self.`code` = try container.decode(String.self, forKey: WireKey("code"))
        self.`requestId` = try container.decode(String.self, forKey: WireKey("request_id"))
        let known = Set(["message","type","param","code","request_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIErrorError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`message`, forKey: WireKey("message"))
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`param`, forKey: WireKey("param"))
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encode(`requestId`, forKey: WireKey("request_id"))
    }
}

public struct OpenAIError: Codable, Sendable, Equatable {
    public var `error`: OpenAIErrorError
    public init(`error`: OpenAIErrorError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(OpenAIErrorError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public struct OpenAIJSONSchema: Codable, Sendable, Equatable {
    public var `name`: String
    public var `description`: Presence<String>
    public var `schema`: [String: JSONValue]
    public var `strict`: Presence<Bool>
    public init(`name`: String, `schema`: [String: JSONValue], `description`: Presence<String> = .omitted, `strict`: Presence<Bool> = .omitted) {
        self.`name` = `name`
        self.`description` = `description`
        self.`schema` = `schema`
        self.`strict` = `strict`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`description` = try container.presence(String.self, "description", nullable: false)
        self.`schema` = try container.decode([String: JSONValue].self, forKey: WireKey("schema"))
        self.`strict` = try container.presence(Bool.self, "strict", nullable: true)
        let known = Set(["name","description","schema","strict"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIJSONSchema: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encodePresence(`description`, "description", nullable: false)
        try container.encode(`schema`, forKey: WireKey("schema"))
        try container.encodePresence(`strict`, "strict", nullable: true)
    }
}

public enum OpenAIModelObject: String, Codable, Sendable, Equatable {
    case `model` = "model"
}

public struct OpenAIModel: Codable, Sendable, Equatable {
    public var `id`: String
    public var `object`: OpenAIModelObject
    public var `created`: Int64
    public var `ownedBy`: String
    public var `llmProxyTextOffering`: Presence<PublicProviderOffering>
    public init(`id`: String, `object`: OpenAIModelObject, `created`: Int64, `ownedBy`: String, `llmProxyTextOffering`: Presence<PublicProviderOffering> = .omitted) {
        self.`id` = `id`
        self.`object` = `object`
        self.`created` = `created`
        self.`ownedBy` = `ownedBy`
        self.`llmProxyTextOffering` = `llmProxyTextOffering`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`object` = try container.decode(OpenAIModelObject.self, forKey: WireKey("object"))
        self.`created` = try container.decode(Int64.self, forKey: WireKey("created"))
        self.`ownedBy` = try container.decode(String.self, forKey: WireKey("owned_by"))
        self.`llmProxyTextOffering` = try container.presence(PublicProviderOffering.self, "llm_proxy_text_offering", nullable: false)
        let known = Set(["id","object","created","owned_by","llm_proxy_text_offering"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIModel: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`object`, forKey: WireKey("object"))
        try container.encode(`created`, forKey: WireKey("created"))
        try container.encode(`ownedBy`, forKey: WireKey("owned_by"))
        try container.encodePresence(`llmProxyTextOffering`, "llm_proxy_text_offering", nullable: false)
    }
}

public enum OpenAIModelsObject: String, Codable, Sendable, Equatable {
    case `list` = "list"
}

public struct OpenAIModels: Codable, Sendable, Equatable {
    public var `object`: OpenAIModelsObject
    public var `data`: [OpenAIModel]
    public init(`object`: OpenAIModelsObject, `data`: [OpenAIModel]) {
        self.`object` = `object`
        self.`data` = `data`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`object` = try container.decode(OpenAIModelsObject.self, forKey: WireKey("object"))
        self.`data` = try container.decode([OpenAIModel].self, forKey: WireKey("data"))
        let known = Set(["object","data"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIModels: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`object`, forKey: WireKey("object"))
        try container.encode(`data`, forKey: WireKey("data"))
    }
}

public enum OpenAIResponseObject: String, Codable, Sendable, Equatable {
    case `response` = "response"
}

public enum OpenAIResponseStatus: String, Codable, Sendable, Equatable {
    case `completed` = "completed"
}

public enum OpenAIResponseToolChoiceVariant1: String, Codable, Sendable, Equatable {
    case `auto` = "auto"
    case `none` = "none"
    case `required` = "required"
}

public enum OpenAIResponseToolChoiceVariant2Type: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIResponseToolChoiceVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseToolChoiceVariant2Type
    public var `name`: String
    public init(`type`: OpenAIResponseToolChoiceVariant2Type, `name`: String) {
        self.`type` = `type`
        self.`name` = `name`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseToolChoiceVariant2Type.self, forKey: WireKey("type"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        let known = Set(["type","name"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseToolChoiceVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`name`, forKey: WireKey("name"))
    }
}

public indirect enum OpenAIResponseToolChoice: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponseToolChoiceVariant1)
    case `variant2`(OpenAIResponseToolChoiceVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponseToolChoiceVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponseToolChoiceVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponseToolChoice: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponseTruncation: String, Codable, Sendable, Equatable {
    case `disabled` = "disabled"
}

public struct OpenAIResponseMetadata: Codable, Sendable, Equatable {
    public init() {}
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        guard container.allKeys.isEmpty else { throw SDKError.invalidResponse("OpenAIResponseMetadata: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws { _ = encoder.container(keyedBy: WireKey.self) }
}

public struct OpenAIResponse: Codable, Sendable, Equatable {
    public var `id`: String
    public var `object`: OpenAIResponseObject
    public var `createdAt`: Int64
    public var `completedAt`: Int64
    public var `status`: OpenAIResponseStatus
    public var `model`: String
    public var `output`: [OpenAIResponseOutputItem]
    public var `error`: Nullable<JSONNull>
    public var `incompleteDetails`: Nullable<JSONNull>
    public var `instructions`: Presence<String>
    public var `maxOutputTokens`: Presence<Int64>
    public var `parallelToolCalls`: Presence<Bool>
    public var `previousResponseId`: Presence<JSONNull>
    public var `store`: Bool
    public var `tools`: Presence<[OpenAIResponsesTool]>
    public var `toolChoice`: Presence<OpenAIResponseToolChoice>
    public var `truncation`: Presence<OpenAIResponseTruncation>
    public var `metadata`: Presence<OpenAIResponseMetadata>
    public var `usage`: Nullable<OpenAIResponsesUsage>
    public var `temperature`: Presence<JSONNull>
    public var `topP`: Presence<JSONNull>
    public init(`id`: String, `object`: OpenAIResponseObject, `createdAt`: Int64, `completedAt`: Int64, `status`: OpenAIResponseStatus, `model`: String, `output`: [OpenAIResponseOutputItem], `error`: Nullable<JSONNull>, `incompleteDetails`: Nullable<JSONNull>, `store`: Bool, `usage`: Nullable<OpenAIResponsesUsage>, `instructions`: Presence<String> = .omitted, `maxOutputTokens`: Presence<Int64> = .omitted, `parallelToolCalls`: Presence<Bool> = .omitted, `previousResponseId`: Presence<JSONNull> = .omitted, `tools`: Presence<[OpenAIResponsesTool]> = .omitted, `toolChoice`: Presence<OpenAIResponseToolChoice> = .omitted, `truncation`: Presence<OpenAIResponseTruncation> = .omitted, `metadata`: Presence<OpenAIResponseMetadata> = .omitted, `temperature`: Presence<JSONNull> = .omitted, `topP`: Presence<JSONNull> = .omitted) {
        self.`id` = `id`
        self.`object` = `object`
        self.`createdAt` = `createdAt`
        self.`completedAt` = `completedAt`
        self.`status` = `status`
        self.`model` = `model`
        self.`output` = `output`
        self.`error` = `error`
        self.`incompleteDetails` = `incompleteDetails`
        self.`instructions` = `instructions`
        self.`maxOutputTokens` = `maxOutputTokens`
        self.`parallelToolCalls` = `parallelToolCalls`
        self.`previousResponseId` = `previousResponseId`
        self.`store` = `store`
        self.`tools` = `tools`
        self.`toolChoice` = `toolChoice`
        self.`truncation` = `truncation`
        self.`metadata` = `metadata`
        self.`usage` = `usage`
        self.`temperature` = `temperature`
        self.`topP` = `topP`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`object` = try container.decode(OpenAIResponseObject.self, forKey: WireKey("object"))
        self.`createdAt` = try container.decode(Int64.self, forKey: WireKey("created_at"))
        self.`completedAt` = try container.decode(Int64.self, forKey: WireKey("completed_at"))
        self.`status` = try container.decode(OpenAIResponseStatus.self, forKey: WireKey("status"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`output` = try container.decode([OpenAIResponseOutputItem].self, forKey: WireKey("output"))
        self.`error` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("error"))
        self.`incompleteDetails` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("incomplete_details"))
        self.`instructions` = try container.presence(String.self, "instructions", nullable: true)
        self.`maxOutputTokens` = try container.presence(Int64.self, "max_output_tokens", nullable: true)
        self.`parallelToolCalls` = try container.presence(Bool.self, "parallel_tool_calls", nullable: false)
        self.`previousResponseId` = try container.presence(JSONNull.self, "previous_response_id", nullable: true)
        self.`store` = try container.decode(Bool.self, forKey: WireKey("store"))
        self.`tools` = try container.presence([OpenAIResponsesTool].self, "tools", nullable: false)
        self.`toolChoice` = try container.presence(OpenAIResponseToolChoice.self, "tool_choice", nullable: false)
        self.`truncation` = try container.presence(OpenAIResponseTruncation.self, "truncation", nullable: false)
        self.`metadata` = try container.presence(OpenAIResponseMetadata.self, "metadata", nullable: false)
        self.`usage` = try container.decode(Nullable<OpenAIResponsesUsage>.self, forKey: WireKey("usage"))
        self.`temperature` = try container.presence(JSONNull.self, "temperature", nullable: true)
        self.`topP` = try container.presence(JSONNull.self, "top_p", nullable: true)
        let known = Set(["id","object","created_at","completed_at","status","model","output","error","incomplete_details","instructions","max_output_tokens","parallel_tool_calls","previous_response_id","store","tools","tool_choice","truncation","metadata","usage","temperature","top_p"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponse: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`object`, forKey: WireKey("object"))
        try container.encode(`createdAt`, forKey: WireKey("created_at"))
        try container.encode(`completedAt`, forKey: WireKey("completed_at"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`output`, forKey: WireKey("output"))
        try container.encode(`error`, forKey: WireKey("error"))
        try container.encode(`incompleteDetails`, forKey: WireKey("incomplete_details"))
        try container.encodePresence(`instructions`, "instructions", nullable: true)
        try container.encodePresence(`maxOutputTokens`, "max_output_tokens", nullable: true)
        try container.encodePresence(`parallelToolCalls`, "parallel_tool_calls", nullable: false)
        try container.encodePresence(`previousResponseId`, "previous_response_id", nullable: true)
        try container.encode(`store`, forKey: WireKey("store"))
        try container.encodePresence(`tools`, "tools", nullable: false)
        try container.encodePresence(`toolChoice`, "tool_choice", nullable: false)
        try container.encodePresence(`truncation`, "truncation", nullable: false)
        try container.encodePresence(`metadata`, "metadata", nullable: false)
        try container.encode(`usage`, forKey: WireKey("usage"))
        try container.encodePresence(`temperature`, "temperature", nullable: true)
        try container.encodePresence(`topP`, "top_p", nullable: true)
    }
}

public enum OpenAIResponseContentPartType: String, Codable, Sendable, Equatable {
    case `inputText` = "input_text"
    case `outputText` = "output_text"
}

public struct OpenAIResponseContentPart: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseContentPartType
    public var `text`: String
    public var `annotations`: Presence<[JSONValue]>
    public var `logprobs`: Presence<[JSONValue]>
    public init(`type`: OpenAIResponseContentPartType, `text`: String, `annotations`: Presence<[JSONValue]> = .omitted, `logprobs`: Presence<[JSONValue]> = .omitted) {
        self.`type` = `type`
        self.`text` = `text`
        self.`annotations` = `annotations`
        self.`logprobs` = `logprobs`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseContentPartType.self, forKey: WireKey("type"))
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        self.`annotations` = try container.presence([JSONValue].self, "annotations", nullable: false)
        self.`logprobs` = try container.presence([JSONValue].self, "logprobs", nullable: false)
        let known = Set(["type","text","annotations","logprobs"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseContentPart: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`text`, forKey: WireKey("text"))
        try container.encodePresence(`annotations`, "annotations", nullable: false)
        try container.encodePresence(`logprobs`, "logprobs", nullable: false)
    }
}

public enum OpenAIResponseEventVariant1Type: String, Codable, Sendable, Equatable {
    case `responseCreated` = "response.created"
}

public struct OpenAIResponseEventVariant1: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant1Type
    public var `sequenceNumber`: Int64
    public var `response`: OpenAIResponsePending
    public init(`type`: OpenAIResponseEventVariant1Type, `sequenceNumber`: Int64, `response`: OpenAIResponsePending) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`response` = `response`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant1Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`response` = try container.decode(OpenAIResponsePending.self, forKey: WireKey("response"))
        let known = Set(["type","sequence_number","response"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`response`, forKey: WireKey("response"))
    }
}

public enum OpenAIResponseEventVariant2Type: String, Codable, Sendable, Equatable {
    case `responseInProgress` = "response.in_progress"
}

public struct OpenAIResponseEventVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant2Type
    public var `sequenceNumber`: Int64
    public var `response`: OpenAIResponsePending
    public init(`type`: OpenAIResponseEventVariant2Type, `sequenceNumber`: Int64, `response`: OpenAIResponsePending) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`response` = `response`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant2Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`response` = try container.decode(OpenAIResponsePending.self, forKey: WireKey("response"))
        let known = Set(["type","sequence_number","response"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`response`, forKey: WireKey("response"))
    }
}

public enum OpenAIResponseEventVariant3Type: String, Codable, Sendable, Equatable {
    case `responseCompleted` = "response.completed"
}

public struct OpenAIResponseEventVariant3: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant3Type
    public var `sequenceNumber`: Int64
    public var `response`: OpenAIResponse
    public init(`type`: OpenAIResponseEventVariant3Type, `sequenceNumber`: Int64, `response`: OpenAIResponse) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`response` = `response`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant3Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`response` = try container.decode(OpenAIResponse.self, forKey: WireKey("response"))
        let known = Set(["type","sequence_number","response"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant3: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`response`, forKey: WireKey("response"))
    }
}

public enum OpenAIResponseEventVariant4Type: String, Codable, Sendable, Equatable {
    case `responseOutputItemAdded` = "response.output_item.added"
}

public struct OpenAIResponseEventVariant4: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant4Type
    public var `sequenceNumber`: Int64
    public var `outputIndex`: Int64
    public var `item`: OpenAIResponsePendingItem
    public init(`type`: OpenAIResponseEventVariant4Type, `sequenceNumber`: Int64, `outputIndex`: Int64, `item`: OpenAIResponsePendingItem) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`outputIndex` = `outputIndex`
        self.`item` = `item`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant4Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`item` = try container.decode(OpenAIResponsePendingItem.self, forKey: WireKey("item"))
        let known = Set(["type","sequence_number","output_index","item"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant4: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`item`, forKey: WireKey("item"))
    }
}

public enum OpenAIResponseEventVariant5Type: String, Codable, Sendable, Equatable {
    case `responseOutputItemDone` = "response.output_item.done"
}

public struct OpenAIResponseEventVariant5: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant5Type
    public var `sequenceNumber`: Int64
    public var `outputIndex`: Int64
    public var `item`: OpenAIResponseOutputItem
    public init(`type`: OpenAIResponseEventVariant5Type, `sequenceNumber`: Int64, `outputIndex`: Int64, `item`: OpenAIResponseOutputItem) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`outputIndex` = `outputIndex`
        self.`item` = `item`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant5Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`item` = try container.decode(OpenAIResponseOutputItem.self, forKey: WireKey("item"))
        let known = Set(["type","sequence_number","output_index","item"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant5: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`item`, forKey: WireKey("item"))
    }
}

public enum OpenAIResponseEventVariant6Type: String, Codable, Sendable, Equatable {
    case `responseContentPartAdded` = "response.content_part.added"
}

public struct OpenAIResponseEventVariant6: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant6Type
    public var `sequenceNumber`: Int64
    public var `itemId`: String
    public var `outputIndex`: Int64
    public var `contentIndex`: Int64
    public var `part`: OpenAIResponseContentPart
    public init(`type`: OpenAIResponseEventVariant6Type, `sequenceNumber`: Int64, `itemId`: String, `outputIndex`: Int64, `contentIndex`: Int64, `part`: OpenAIResponseContentPart) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`itemId` = `itemId`
        self.`outputIndex` = `outputIndex`
        self.`contentIndex` = `contentIndex`
        self.`part` = `part`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant6Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`itemId` = try container.decode(String.self, forKey: WireKey("item_id"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`contentIndex` = try container.decode(Int64.self, forKey: WireKey("content_index"))
        self.`part` = try container.decode(OpenAIResponseContentPart.self, forKey: WireKey("part"))
        let known = Set(["type","sequence_number","item_id","output_index","content_index","part"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant6: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`itemId`, forKey: WireKey("item_id"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`contentIndex`, forKey: WireKey("content_index"))
        try container.encode(`part`, forKey: WireKey("part"))
    }
}

public enum OpenAIResponseEventVariant7Type: String, Codable, Sendable, Equatable {
    case `responseContentPartDone` = "response.content_part.done"
}

public struct OpenAIResponseEventVariant7: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant7Type
    public var `sequenceNumber`: Int64
    public var `itemId`: String
    public var `outputIndex`: Int64
    public var `contentIndex`: Int64
    public var `part`: OpenAIResponseContentPart
    public init(`type`: OpenAIResponseEventVariant7Type, `sequenceNumber`: Int64, `itemId`: String, `outputIndex`: Int64, `contentIndex`: Int64, `part`: OpenAIResponseContentPart) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`itemId` = `itemId`
        self.`outputIndex` = `outputIndex`
        self.`contentIndex` = `contentIndex`
        self.`part` = `part`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant7Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`itemId` = try container.decode(String.self, forKey: WireKey("item_id"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`contentIndex` = try container.decode(Int64.self, forKey: WireKey("content_index"))
        self.`part` = try container.decode(OpenAIResponseContentPart.self, forKey: WireKey("part"))
        let known = Set(["type","sequence_number","item_id","output_index","content_index","part"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant7: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`itemId`, forKey: WireKey("item_id"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`contentIndex`, forKey: WireKey("content_index"))
        try container.encode(`part`, forKey: WireKey("part"))
    }
}

public enum OpenAIResponseEventVariant8Type: String, Codable, Sendable, Equatable {
    case `responseOutputTextDelta` = "response.output_text.delta"
}

public struct OpenAIResponseEventVariant8: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant8Type
    public var `sequenceNumber`: Int64
    public var `itemId`: String
    public var `outputIndex`: Int64
    public var `contentIndex`: Int64
    public var `delta`: String
    public var `logprobs`: [JSONValue]
    public init(`type`: OpenAIResponseEventVariant8Type, `sequenceNumber`: Int64, `itemId`: String, `outputIndex`: Int64, `contentIndex`: Int64, `delta`: String, `logprobs`: [JSONValue]) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`itemId` = `itemId`
        self.`outputIndex` = `outputIndex`
        self.`contentIndex` = `contentIndex`
        self.`delta` = `delta`
        self.`logprobs` = `logprobs`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant8Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`itemId` = try container.decode(String.self, forKey: WireKey("item_id"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`contentIndex` = try container.decode(Int64.self, forKey: WireKey("content_index"))
        self.`delta` = try container.decode(String.self, forKey: WireKey("delta"))
        self.`logprobs` = try container.decode([JSONValue].self, forKey: WireKey("logprobs"))
        let known = Set(["type","sequence_number","item_id","output_index","content_index","delta","logprobs"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant8: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`itemId`, forKey: WireKey("item_id"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`contentIndex`, forKey: WireKey("content_index"))
        try container.encode(`delta`, forKey: WireKey("delta"))
        try container.encode(`logprobs`, forKey: WireKey("logprobs"))
    }
}

public enum OpenAIResponseEventVariant9Type: String, Codable, Sendable, Equatable {
    case `responseOutputTextDone` = "response.output_text.done"
}

public struct OpenAIResponseEventVariant9: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant9Type
    public var `sequenceNumber`: Int64
    public var `itemId`: String
    public var `outputIndex`: Int64
    public var `contentIndex`: Int64
    public var `text`: String
    public var `logprobs`: [JSONValue]
    public init(`type`: OpenAIResponseEventVariant9Type, `sequenceNumber`: Int64, `itemId`: String, `outputIndex`: Int64, `contentIndex`: Int64, `text`: String, `logprobs`: [JSONValue]) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`itemId` = `itemId`
        self.`outputIndex` = `outputIndex`
        self.`contentIndex` = `contentIndex`
        self.`text` = `text`
        self.`logprobs` = `logprobs`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant9Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`itemId` = try container.decode(String.self, forKey: WireKey("item_id"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`contentIndex` = try container.decode(Int64.self, forKey: WireKey("content_index"))
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        self.`logprobs` = try container.decode([JSONValue].self, forKey: WireKey("logprobs"))
        let known = Set(["type","sequence_number","item_id","output_index","content_index","text","logprobs"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant9: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`itemId`, forKey: WireKey("item_id"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`contentIndex`, forKey: WireKey("content_index"))
        try container.encode(`text`, forKey: WireKey("text"))
        try container.encode(`logprobs`, forKey: WireKey("logprobs"))
    }
}

public enum OpenAIResponseEventVariant10Type: String, Codable, Sendable, Equatable {
    case `responseFunctionCallArgumentsDelta` = "response.function_call_arguments.delta"
}

public struct OpenAIResponseEventVariant10: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant10Type
    public var `sequenceNumber`: Int64
    public var `itemId`: String
    public var `outputIndex`: Int64
    public var `delta`: String
    public init(`type`: OpenAIResponseEventVariant10Type, `sequenceNumber`: Int64, `itemId`: String, `outputIndex`: Int64, `delta`: String) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`itemId` = `itemId`
        self.`outputIndex` = `outputIndex`
        self.`delta` = `delta`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant10Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`itemId` = try container.decode(String.self, forKey: WireKey("item_id"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`delta` = try container.decode(String.self, forKey: WireKey("delta"))
        let known = Set(["type","sequence_number","item_id","output_index","delta"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant10: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`itemId`, forKey: WireKey("item_id"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`delta`, forKey: WireKey("delta"))
    }
}

public enum OpenAIResponseEventVariant11Type: String, Codable, Sendable, Equatable {
    case `responseFunctionCallArgumentsDone` = "response.function_call_arguments.done"
}

public struct OpenAIResponseEventVariant11: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseEventVariant11Type
    public var `sequenceNumber`: Int64
    public var `itemId`: String
    public var `outputIndex`: Int64
    public var `arguments`: String
    public var `name`: String
    public init(`type`: OpenAIResponseEventVariant11Type, `sequenceNumber`: Int64, `itemId`: String, `outputIndex`: Int64, `arguments`: String, `name`: String) {
        self.`type` = `type`
        self.`sequenceNumber` = `sequenceNumber`
        self.`itemId` = `itemId`
        self.`outputIndex` = `outputIndex`
        self.`arguments` = `arguments`
        self.`name` = `name`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseEventVariant11Type.self, forKey: WireKey("type"))
        self.`sequenceNumber` = try container.decode(Int64.self, forKey: WireKey("sequence_number"))
        self.`itemId` = try container.decode(String.self, forKey: WireKey("item_id"))
        self.`outputIndex` = try container.decode(Int64.self, forKey: WireKey("output_index"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        let known = Set(["type","sequence_number","item_id","output_index","arguments","name"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseEventVariant11: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`sequenceNumber`, forKey: WireKey("sequence_number"))
        try container.encode(`itemId`, forKey: WireKey("item_id"))
        try container.encode(`outputIndex`, forKey: WireKey("output_index"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
        try container.encode(`name`, forKey: WireKey("name"))
    }
}

public indirect enum OpenAIResponseEvent: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponseEventVariant1)
    case `variant2`(OpenAIResponseEventVariant2)
    case `variant3`(OpenAIResponseEventVariant3)
    case `variant4`(OpenAIResponseEventVariant4)
    case `variant5`(OpenAIResponseEventVariant5)
    case `variant6`(OpenAIResponseEventVariant6)
    case `variant7`(OpenAIResponseEventVariant7)
    case `variant8`(OpenAIResponseEventVariant8)
    case `variant9`(OpenAIResponseEventVariant9)
    case `variant10`(OpenAIResponseEventVariant10)
    case `variant11`(OpenAIResponseEventVariant11)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponseEventVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponseEventVariant2(from: decoder) { self = .`variant2`(value); return }
        if let value = try? OpenAIResponseEventVariant3(from: decoder) { self = .`variant3`(value); return }
        if let value = try? OpenAIResponseEventVariant4(from: decoder) { self = .`variant4`(value); return }
        if let value = try? OpenAIResponseEventVariant5(from: decoder) { self = .`variant5`(value); return }
        if let value = try? OpenAIResponseEventVariant6(from: decoder) { self = .`variant6`(value); return }
        if let value = try? OpenAIResponseEventVariant7(from: decoder) { self = .`variant7`(value); return }
        if let value = try? OpenAIResponseEventVariant8(from: decoder) { self = .`variant8`(value); return }
        if let value = try? OpenAIResponseEventVariant9(from: decoder) { self = .`variant9`(value); return }
        if let value = try? OpenAIResponseEventVariant10(from: decoder) { self = .`variant10`(value); return }
        if let value = try? OpenAIResponseEventVariant11(from: decoder) { self = .`variant11`(value); return }
        throw SDKError.invalidResponse("OpenAIResponseEvent: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        case .`variant4`(let value): try value.encode(to: encoder)
        case .`variant5`(let value): try value.encode(to: encoder)
        case .`variant6`(let value): try value.encode(to: encoder)
        case .`variant7`(let value): try value.encode(to: encoder)
        case .`variant8`(let value): try value.encode(to: encoder)
        case .`variant9`(let value): try value.encode(to: encoder)
        case .`variant10`(let value): try value.encode(to: encoder)
        case .`variant11`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponseInputItemVariant1Type: String, Codable, Sendable, Equatable {
    case `message` = "message"
}

public enum OpenAIResponseInputItemVariant1Role: String, Codable, Sendable, Equatable {
    case `system` = "system"
    case `developer` = "developer"
    case `user` = "user"
    case `assistant` = "assistant"
}

public indirect enum OpenAIResponseInputItemVariant1Content: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([OpenAIResponseContentPart])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [OpenAIResponseContentPart](from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponseInputItemVariant1Content: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponseInputItemVariant1Status: String, Codable, Sendable, Equatable {
    case `completed` = "completed"
    case `inProgress` = "in_progress"
    case `incomplete` = "incomplete"
}

public struct OpenAIResponseInputItemVariant1: Codable, Sendable, Equatable {
    public var `type`: Presence<OpenAIResponseInputItemVariant1Type>
    public var `role`: OpenAIResponseInputItemVariant1Role
    public var `content`: OpenAIResponseInputItemVariant1Content
    public var `id`: Presence<String>
    public var `status`: Presence<OpenAIResponseInputItemVariant1Status>
    public init(`role`: OpenAIResponseInputItemVariant1Role, `content`: OpenAIResponseInputItemVariant1Content, `type`: Presence<OpenAIResponseInputItemVariant1Type> = .omitted, `id`: Presence<String> = .omitted, `status`: Presence<OpenAIResponseInputItemVariant1Status> = .omitted) {
        self.`type` = `type`
        self.`role` = `role`
        self.`content` = `content`
        self.`id` = `id`
        self.`status` = `status`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.presence(OpenAIResponseInputItemVariant1Type.self, "type", nullable: false)
        self.`role` = try container.decode(OpenAIResponseInputItemVariant1Role.self, forKey: WireKey("role"))
        self.`content` = try container.decode(OpenAIResponseInputItemVariant1Content.self, forKey: WireKey("content"))
        self.`id` = try container.presence(String.self, "id", nullable: false)
        self.`status` = try container.presence(OpenAIResponseInputItemVariant1Status.self, "status", nullable: false)
        let known = Set(["type","role","content","id","status"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseInputItemVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`type`, "type", nullable: false)
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
        try container.encodePresence(`id`, "id", nullable: false)
        try container.encodePresence(`status`, "status", nullable: false)
    }
}

public enum OpenAIResponseInputItemVariant2Type: String, Codable, Sendable, Equatable {
    case `functionCall` = "function_call"
}

public enum OpenAIResponseInputItemVariant2Status: String, Codable, Sendable, Equatable {
    case `completed` = "completed"
    case `inProgress` = "in_progress"
    case `incomplete` = "incomplete"
}

public struct OpenAIResponseInputItemVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseInputItemVariant2Type
    public var `id`: Presence<String>
    public var `status`: Presence<OpenAIResponseInputItemVariant2Status>
    public var `callId`: String
    public var `name`: String
    public var `arguments`: String
    public init(`type`: OpenAIResponseInputItemVariant2Type, `callId`: String, `name`: String, `arguments`: String, `id`: Presence<String> = .omitted, `status`: Presence<OpenAIResponseInputItemVariant2Status> = .omitted) {
        self.`type` = `type`
        self.`id` = `id`
        self.`status` = `status`
        self.`callId` = `callId`
        self.`name` = `name`
        self.`arguments` = `arguments`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseInputItemVariant2Type.self, forKey: WireKey("type"))
        self.`id` = try container.presence(String.self, "id", nullable: false)
        self.`status` = try container.presence(OpenAIResponseInputItemVariant2Status.self, "status", nullable: false)
        self.`callId` = try container.decode(String.self, forKey: WireKey("call_id"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        let known = Set(["type","id","status","call_id","name","arguments"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseInputItemVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`id`, "id", nullable: false)
        try container.encodePresence(`status`, "status", nullable: false)
        try container.encode(`callId`, forKey: WireKey("call_id"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
    }
}

public enum OpenAIResponseInputItemVariant3Type: String, Codable, Sendable, Equatable {
    case `functionCallOutput` = "function_call_output"
}

public struct OpenAIResponseInputItemVariant3: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseInputItemVariant3Type
    public var `id`: Presence<String>
    public var `callId`: String
    public var `output`: String
    public init(`type`: OpenAIResponseInputItemVariant3Type, `callId`: String, `output`: String, `id`: Presence<String> = .omitted) {
        self.`type` = `type`
        self.`id` = `id`
        self.`callId` = `callId`
        self.`output` = `output`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseInputItemVariant3Type.self, forKey: WireKey("type"))
        self.`id` = try container.presence(String.self, "id", nullable: false)
        self.`callId` = try container.decode(String.self, forKey: WireKey("call_id"))
        self.`output` = try container.decode(String.self, forKey: WireKey("output"))
        let known = Set(["type","id","call_id","output"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseInputItemVariant3: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`id`, "id", nullable: false)
        try container.encode(`callId`, forKey: WireKey("call_id"))
        try container.encode(`output`, forKey: WireKey("output"))
    }
}

public indirect enum OpenAIResponseInputItem: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponseInputItemVariant1)
    case `variant2`(OpenAIResponseInputItemVariant2)
    case `variant3`(OpenAIResponseInputItemVariant3)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponseInputItemVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponseInputItemVariant2(from: decoder) { self = .`variant2`(value); return }
        if let value = try? OpenAIResponseInputItemVariant3(from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("OpenAIResponseInputItem: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponseOutputItemVariant1Type: String, Codable, Sendable, Equatable {
    case `message` = "message"
}

public enum OpenAIResponseOutputItemVariant1Status: String, Codable, Sendable, Equatable {
    case `completed` = "completed"
}

public enum OpenAIResponseOutputItemVariant1Role: String, Codable, Sendable, Equatable {
    case `assistant` = "assistant"
}

public struct OpenAIResponseOutputItemVariant1: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseOutputItemVariant1Type
    public var `id`: String
    public var `status`: OpenAIResponseOutputItemVariant1Status
    public var `role`: OpenAIResponseOutputItemVariant1Role
    public var `content`: [OpenAIResponseContentPart]
    public init(`type`: OpenAIResponseOutputItemVariant1Type, `id`: String, `status`: OpenAIResponseOutputItemVariant1Status, `role`: OpenAIResponseOutputItemVariant1Role, `content`: [OpenAIResponseContentPart]) {
        self.`type` = `type`
        self.`id` = `id`
        self.`status` = `status`
        self.`role` = `role`
        self.`content` = `content`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseOutputItemVariant1Type.self, forKey: WireKey("type"))
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`status` = try container.decode(OpenAIResponseOutputItemVariant1Status.self, forKey: WireKey("status"))
        self.`role` = try container.decode(OpenAIResponseOutputItemVariant1Role.self, forKey: WireKey("role"))
        self.`content` = try container.decode([OpenAIResponseContentPart].self, forKey: WireKey("content"))
        let known = Set(["type","id","status","role","content"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseOutputItemVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
    }
}

public enum OpenAIResponseOutputItemVariant2Type: String, Codable, Sendable, Equatable {
    case `functionCall` = "function_call"
}

public enum OpenAIResponseOutputItemVariant2Status: String, Codable, Sendable, Equatable {
    case `completed` = "completed"
}

public struct OpenAIResponseOutputItemVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponseOutputItemVariant2Type
    public var `id`: String
    public var `status`: OpenAIResponseOutputItemVariant2Status
    public var `callId`: String
    public var `name`: String
    public var `arguments`: String
    public init(`type`: OpenAIResponseOutputItemVariant2Type, `id`: String, `status`: OpenAIResponseOutputItemVariant2Status, `callId`: String, `name`: String, `arguments`: String) {
        self.`type` = `type`
        self.`id` = `id`
        self.`status` = `status`
        self.`callId` = `callId`
        self.`name` = `name`
        self.`arguments` = `arguments`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponseOutputItemVariant2Type.self, forKey: WireKey("type"))
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`status` = try container.decode(OpenAIResponseOutputItemVariant2Status.self, forKey: WireKey("status"))
        self.`callId` = try container.decode(String.self, forKey: WireKey("call_id"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        let known = Set(["type","id","status","call_id","name","arguments"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponseOutputItemVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`callId`, forKey: WireKey("call_id"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
    }
}

public indirect enum OpenAIResponseOutputItem: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponseOutputItemVariant1)
    case `variant2`(OpenAIResponseOutputItemVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponseOutputItemVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponseOutputItemVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponseOutputItem: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponsePendingObject: String, Codable, Sendable, Equatable {
    case `response` = "response"
}

public enum OpenAIResponsePendingStatus: String, Codable, Sendable, Equatable {
    case `inProgress` = "in_progress"
}

public enum OpenAIResponsePendingToolChoiceVariant1: String, Codable, Sendable, Equatable {
    case `auto` = "auto"
    case `none` = "none"
    case `required` = "required"
}

public enum OpenAIResponsePendingToolChoiceVariant2Type: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIResponsePendingToolChoiceVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsePendingToolChoiceVariant2Type
    public var `name`: String
    public init(`type`: OpenAIResponsePendingToolChoiceVariant2Type, `name`: String) {
        self.`type` = `type`
        self.`name` = `name`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsePendingToolChoiceVariant2Type.self, forKey: WireKey("type"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        let known = Set(["type","name"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsePendingToolChoiceVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`name`, forKey: WireKey("name"))
    }
}

public indirect enum OpenAIResponsePendingToolChoice: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponsePendingToolChoiceVariant1)
    case `variant2`(OpenAIResponsePendingToolChoiceVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponsePendingToolChoiceVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponsePendingToolChoiceVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponsePendingToolChoice: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponsePendingTruncation: String, Codable, Sendable, Equatable {
    case `disabled` = "disabled"
}

public struct OpenAIResponsePendingMetadata: Codable, Sendable, Equatable {
    public init() {}
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        guard container.allKeys.isEmpty else { throw SDKError.invalidResponse("OpenAIResponsePendingMetadata: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws { _ = encoder.container(keyedBy: WireKey.self) }
}

public struct OpenAIResponsePending: Codable, Sendable, Equatable {
    public var `id`: String
    public var `object`: OpenAIResponsePendingObject
    public var `createdAt`: Int64
    public var `completedAt`: Nullable<JSONNull>
    public var `status`: OpenAIResponsePendingStatus
    public var `model`: String
    public var `output`: [JSONValue]
    public var `error`: Nullable<JSONNull>
    public var `incompleteDetails`: Nullable<JSONNull>
    public var `instructions`: Presence<String>
    public var `maxOutputTokens`: Presence<Int64>
    public var `parallelToolCalls`: Presence<Bool>
    public var `previousResponseId`: Presence<JSONNull>
    public var `store`: Bool
    public var `tools`: Presence<[OpenAIResponsesTool]>
    public var `toolChoice`: Presence<OpenAIResponsePendingToolChoice>
    public var `truncation`: Presence<OpenAIResponsePendingTruncation>
    public var `metadata`: Presence<OpenAIResponsePendingMetadata>
    public var `usage`: Nullable<JSONNull>
    public var `temperature`: Presence<JSONNull>
    public var `topP`: Presence<JSONNull>
    public init(`id`: String, `object`: OpenAIResponsePendingObject, `createdAt`: Int64, `completedAt`: Nullable<JSONNull>, `status`: OpenAIResponsePendingStatus, `model`: String, `output`: [JSONValue], `error`: Nullable<JSONNull>, `incompleteDetails`: Nullable<JSONNull>, `store`: Bool, `usage`: Nullable<JSONNull>, `instructions`: Presence<String> = .omitted, `maxOutputTokens`: Presence<Int64> = .omitted, `parallelToolCalls`: Presence<Bool> = .omitted, `previousResponseId`: Presence<JSONNull> = .omitted, `tools`: Presence<[OpenAIResponsesTool]> = .omitted, `toolChoice`: Presence<OpenAIResponsePendingToolChoice> = .omitted, `truncation`: Presence<OpenAIResponsePendingTruncation> = .omitted, `metadata`: Presence<OpenAIResponsePendingMetadata> = .omitted, `temperature`: Presence<JSONNull> = .omitted, `topP`: Presence<JSONNull> = .omitted) {
        self.`id` = `id`
        self.`object` = `object`
        self.`createdAt` = `createdAt`
        self.`completedAt` = `completedAt`
        self.`status` = `status`
        self.`model` = `model`
        self.`output` = `output`
        self.`error` = `error`
        self.`incompleteDetails` = `incompleteDetails`
        self.`instructions` = `instructions`
        self.`maxOutputTokens` = `maxOutputTokens`
        self.`parallelToolCalls` = `parallelToolCalls`
        self.`previousResponseId` = `previousResponseId`
        self.`store` = `store`
        self.`tools` = `tools`
        self.`toolChoice` = `toolChoice`
        self.`truncation` = `truncation`
        self.`metadata` = `metadata`
        self.`usage` = `usage`
        self.`temperature` = `temperature`
        self.`topP` = `topP`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`object` = try container.decode(OpenAIResponsePendingObject.self, forKey: WireKey("object"))
        self.`createdAt` = try container.decode(Int64.self, forKey: WireKey("created_at"))
        self.`completedAt` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("completed_at"))
        self.`status` = try container.decode(OpenAIResponsePendingStatus.self, forKey: WireKey("status"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`output` = try container.decode([JSONValue].self, forKey: WireKey("output"))
        self.`error` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("error"))
        self.`incompleteDetails` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("incomplete_details"))
        self.`instructions` = try container.presence(String.self, "instructions", nullable: true)
        self.`maxOutputTokens` = try container.presence(Int64.self, "max_output_tokens", nullable: true)
        self.`parallelToolCalls` = try container.presence(Bool.self, "parallel_tool_calls", nullable: false)
        self.`previousResponseId` = try container.presence(JSONNull.self, "previous_response_id", nullable: true)
        self.`store` = try container.decode(Bool.self, forKey: WireKey("store"))
        self.`tools` = try container.presence([OpenAIResponsesTool].self, "tools", nullable: false)
        self.`toolChoice` = try container.presence(OpenAIResponsePendingToolChoice.self, "tool_choice", nullable: false)
        self.`truncation` = try container.presence(OpenAIResponsePendingTruncation.self, "truncation", nullable: false)
        self.`metadata` = try container.presence(OpenAIResponsePendingMetadata.self, "metadata", nullable: false)
        self.`usage` = try container.decode(Nullable<JSONNull>.self, forKey: WireKey("usage"))
        self.`temperature` = try container.presence(JSONNull.self, "temperature", nullable: true)
        self.`topP` = try container.presence(JSONNull.self, "top_p", nullable: true)
        let known = Set(["id","object","created_at","completed_at","status","model","output","error","incomplete_details","instructions","max_output_tokens","parallel_tool_calls","previous_response_id","store","tools","tool_choice","truncation","metadata","usage","temperature","top_p"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsePending: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`object`, forKey: WireKey("object"))
        try container.encode(`createdAt`, forKey: WireKey("created_at"))
        try container.encode(`completedAt`, forKey: WireKey("completed_at"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`output`, forKey: WireKey("output"))
        try container.encode(`error`, forKey: WireKey("error"))
        try container.encode(`incompleteDetails`, forKey: WireKey("incomplete_details"))
        try container.encodePresence(`instructions`, "instructions", nullable: true)
        try container.encodePresence(`maxOutputTokens`, "max_output_tokens", nullable: true)
        try container.encodePresence(`parallelToolCalls`, "parallel_tool_calls", nullable: false)
        try container.encodePresence(`previousResponseId`, "previous_response_id", nullable: true)
        try container.encode(`store`, forKey: WireKey("store"))
        try container.encodePresence(`tools`, "tools", nullable: false)
        try container.encodePresence(`toolChoice`, "tool_choice", nullable: false)
        try container.encodePresence(`truncation`, "truncation", nullable: false)
        try container.encodePresence(`metadata`, "metadata", nullable: false)
        try container.encode(`usage`, forKey: WireKey("usage"))
        try container.encodePresence(`temperature`, "temperature", nullable: true)
        try container.encodePresence(`topP`, "top_p", nullable: true)
    }
}

public enum OpenAIResponsePendingItemVariant1Type: String, Codable, Sendable, Equatable {
    case `message` = "message"
}

public enum OpenAIResponsePendingItemVariant1Status: String, Codable, Sendable, Equatable {
    case `inProgress` = "in_progress"
}

public enum OpenAIResponsePendingItemVariant1Role: String, Codable, Sendable, Equatable {
    case `assistant` = "assistant"
}

public struct OpenAIResponsePendingItemVariant1: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsePendingItemVariant1Type
    public var `id`: String
    public var `status`: OpenAIResponsePendingItemVariant1Status
    public var `role`: OpenAIResponsePendingItemVariant1Role
    public var `content`: [OpenAIResponseContentPart]
    public init(`type`: OpenAIResponsePendingItemVariant1Type, `id`: String, `status`: OpenAIResponsePendingItemVariant1Status, `role`: OpenAIResponsePendingItemVariant1Role, `content`: [OpenAIResponseContentPart]) {
        self.`type` = `type`
        self.`id` = `id`
        self.`status` = `status`
        self.`role` = `role`
        self.`content` = `content`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsePendingItemVariant1Type.self, forKey: WireKey("type"))
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`status` = try container.decode(OpenAIResponsePendingItemVariant1Status.self, forKey: WireKey("status"))
        self.`role` = try container.decode(OpenAIResponsePendingItemVariant1Role.self, forKey: WireKey("role"))
        self.`content` = try container.decode([OpenAIResponseContentPart].self, forKey: WireKey("content"))
        let known = Set(["type","id","status","role","content"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsePendingItemVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
    }
}

public enum OpenAIResponsePendingItemVariant2Type: String, Codable, Sendable, Equatable {
    case `functionCall` = "function_call"
}

public enum OpenAIResponsePendingItemVariant2Status: String, Codable, Sendable, Equatable {
    case `inProgress` = "in_progress"
}

public struct OpenAIResponsePendingItemVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsePendingItemVariant2Type
    public var `id`: String
    public var `status`: OpenAIResponsePendingItemVariant2Status
    public var `callId`: String
    public var `name`: String
    public var `arguments`: String
    public init(`type`: OpenAIResponsePendingItemVariant2Type, `id`: String, `status`: OpenAIResponsePendingItemVariant2Status, `callId`: String, `name`: String, `arguments`: String) {
        self.`type` = `type`
        self.`id` = `id`
        self.`status` = `status`
        self.`callId` = `callId`
        self.`name` = `name`
        self.`arguments` = `arguments`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsePendingItemVariant2Type.self, forKey: WireKey("type"))
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`status` = try container.decode(OpenAIResponsePendingItemVariant2Status.self, forKey: WireKey("status"))
        self.`callId` = try container.decode(String.self, forKey: WireKey("call_id"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`arguments` = try container.decode(String.self, forKey: WireKey("arguments"))
        let known = Set(["type","id","status","call_id","name","arguments"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsePendingItemVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`callId`, forKey: WireKey("call_id"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`arguments`, forKey: WireKey("arguments"))
    }
}

public indirect enum OpenAIResponsePendingItem: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponsePendingItemVariant1)
    case `variant2`(OpenAIResponsePendingItemVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponsePendingItemVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponsePendingItemVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponsePendingItem: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum OpenAIResponsesRequestInput: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([OpenAIResponseInputItem])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [OpenAIResponseInputItem](from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponsesRequestInput: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct OpenAIResponsesRequestReasoning: Codable, Sendable, Equatable {
    public var `effort`: Presence<String>
    public var `summary`: Presence<JSONNull>
    public init(`effort`: Presence<String> = .omitted, `summary`: Presence<JSONNull> = .omitted) {
        self.`effort` = `effort`
        self.`summary` = `summary`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`effort` = try container.presence(String.self, "effort", nullable: false)
        self.`summary` = try container.presence(JSONNull.self, "summary", nullable: true)
        let known = Set(["effort","summary"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesRequestReasoning: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`effort`, "effort", nullable: false)
        try container.encodePresence(`summary`, "summary", nullable: true)
    }
}

public enum OpenAIResponsesRequestToolChoiceVariant1: String, Codable, Sendable, Equatable {
    case `auto` = "auto"
    case `none` = "none"
    case `required` = "required"
}

public enum OpenAIResponsesRequestToolChoiceVariant2Type: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIResponsesRequestToolChoiceVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsesRequestToolChoiceVariant2Type
    public var `name`: String
    public init(`type`: OpenAIResponsesRequestToolChoiceVariant2Type, `name`: String) {
        self.`type` = `type`
        self.`name` = `name`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsesRequestToolChoiceVariant2Type.self, forKey: WireKey("type"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        let known = Set(["type","name"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesRequestToolChoiceVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`name`, forKey: WireKey("name"))
    }
}

public indirect enum OpenAIResponsesRequestToolChoice: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponsesRequestToolChoiceVariant1)
    case `variant2`(OpenAIResponsesRequestToolChoiceVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponsesRequestToolChoiceVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponsesRequestToolChoiceVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponsesRequestToolChoice: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum OpenAIResponsesRequestTextFormatVariant1Type: String, Codable, Sendable, Equatable {
    case `text` = "text"
}

public struct OpenAIResponsesRequestTextFormatVariant1: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsesRequestTextFormatVariant1Type
    public var `description`: Presence<String>
    public init(`type`: OpenAIResponsesRequestTextFormatVariant1Type, `description`: Presence<String> = .omitted) {
        self.`type` = `type`
        self.`description` = `description`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsesRequestTextFormatVariant1Type.self, forKey: WireKey("type"))
        self.`description` = try container.presence(String.self, "description", nullable: false)
        let known = Set(["type","description"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesRequestTextFormatVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`description`, "description", nullable: false)
    }
}

public enum OpenAIResponsesRequestTextFormatVariant2Type: String, Codable, Sendable, Equatable {
    case `jsonSchema` = "json_schema"
}

public struct OpenAIResponsesRequestTextFormatVariant2: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsesRequestTextFormatVariant2Type
    public var `name`: String
    public var `description`: Presence<String>
    public var `schema`: [String: JSONValue]
    public var `strict`: Presence<Bool>
    public init(`type`: OpenAIResponsesRequestTextFormatVariant2Type, `name`: String, `schema`: [String: JSONValue], `description`: Presence<String> = .omitted, `strict`: Presence<Bool> = .omitted) {
        self.`type` = `type`
        self.`name` = `name`
        self.`description` = `description`
        self.`schema` = `schema`
        self.`strict` = `strict`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsesRequestTextFormatVariant2Type.self, forKey: WireKey("type"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`description` = try container.presence(String.self, "description", nullable: false)
        self.`schema` = try container.decode([String: JSONValue].self, forKey: WireKey("schema"))
        self.`strict` = try container.presence(Bool.self, "strict", nullable: true)
        let known = Set(["type","name","description","schema","strict"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesRequestTextFormatVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encodePresence(`description`, "description", nullable: false)
        try container.encode(`schema`, forKey: WireKey("schema"))
        try container.encodePresence(`strict`, "strict", nullable: true)
    }
}

public indirect enum OpenAIResponsesRequestTextFormat: Codable, Sendable, Equatable {
    case `variant1`(OpenAIResponsesRequestTextFormatVariant1)
    case `variant2`(OpenAIResponsesRequestTextFormatVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? OpenAIResponsesRequestTextFormatVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? OpenAIResponsesRequestTextFormatVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("OpenAIResponsesRequestTextFormat: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct OpenAIResponsesRequestText: Codable, Sendable, Equatable {
    public var `verbosity`: Presence<JSONNull>
    public var `format`: Presence<OpenAIResponsesRequestTextFormat>
    public init(`verbosity`: Presence<JSONNull> = .omitted, `format`: Presence<OpenAIResponsesRequestTextFormat> = .omitted) {
        self.`verbosity` = `verbosity`
        self.`format` = `format`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`verbosity` = try container.presence(JSONNull.self, "verbosity", nullable: true)
        self.`format` = try container.presence(OpenAIResponsesRequestTextFormat.self, "format", nullable: false)
        let known = Set(["verbosity","format"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesRequestText: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`verbosity`, "verbosity", nullable: true)
        try container.encodePresence(`format`, "format", nullable: false)
    }
}

public struct OpenAIResponsesRequest: Codable, Sendable, Equatable {
    public var `model`: String
    public var `input`: OpenAIResponsesRequestInput
    public var `instructions`: Presence<String>
    public var `maxOutputTokens`: Presence<Int64>
    public var `reasoning`: Presence<OpenAIResponsesRequestReasoning>
    public var `tools`: Presence<[OpenAIResponsesTool]>
    public var `toolChoice`: Presence<OpenAIResponsesRequestToolChoice>
    public var `parallelToolCalls`: Presence<Bool>
    public var `stream`: Presence<Bool>
    public var `store`: Presence<Bool>
    public var `include`: Presence<[JSONValue]>
    public var `promptCacheKey`: Presence<JSONNull>
    public var `text`: Presence<OpenAIResponsesRequestText>
    public init(`model`: String, `input`: OpenAIResponsesRequestInput, `instructions`: Presence<String> = .omitted, `maxOutputTokens`: Presence<Int64> = .omitted, `reasoning`: Presence<OpenAIResponsesRequestReasoning> = .omitted, `tools`: Presence<[OpenAIResponsesTool]> = .omitted, `toolChoice`: Presence<OpenAIResponsesRequestToolChoice> = .omitted, `parallelToolCalls`: Presence<Bool> = .omitted, `stream`: Presence<Bool> = .omitted, `store`: Presence<Bool> = .omitted, `include`: Presence<[JSONValue]> = .omitted, `promptCacheKey`: Presence<JSONNull> = .omitted, `text`: Presence<OpenAIResponsesRequestText> = .omitted) {
        self.`model` = `model`
        self.`input` = `input`
        self.`instructions` = `instructions`
        self.`maxOutputTokens` = `maxOutputTokens`
        self.`reasoning` = `reasoning`
        self.`tools` = `tools`
        self.`toolChoice` = `toolChoice`
        self.`parallelToolCalls` = `parallelToolCalls`
        self.`stream` = `stream`
        self.`store` = `store`
        self.`include` = `include`
        self.`promptCacheKey` = `promptCacheKey`
        self.`text` = `text`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`input` = try container.decode(OpenAIResponsesRequestInput.self, forKey: WireKey("input"))
        self.`instructions` = try container.presence(String.self, "instructions", nullable: false)
        self.`maxOutputTokens` = try container.presence(Int64.self, "max_output_tokens", nullable: false)
        self.`reasoning` = try container.presence(OpenAIResponsesRequestReasoning.self, "reasoning", nullable: false)
        self.`tools` = try container.presence([OpenAIResponsesTool].self, "tools", nullable: false)
        self.`toolChoice` = try container.presence(OpenAIResponsesRequestToolChoice.self, "tool_choice", nullable: false)
        self.`parallelToolCalls` = try container.presence(Bool.self, "parallel_tool_calls", nullable: false)
        self.`stream` = try container.presence(Bool.self, "stream", nullable: false)
        self.`store` = try container.presence(Bool.self, "store", nullable: false)
        self.`include` = try container.presence([JSONValue].self, "include", nullable: false)
        self.`promptCacheKey` = try container.presence(JSONNull.self, "prompt_cache_key", nullable: true)
        self.`text` = try container.presence(OpenAIResponsesRequestText.self, "text", nullable: false)
        let known = Set(["model","input","instructions","max_output_tokens","reasoning","tools","tool_choice","parallel_tool_calls","stream","store","include","prompt_cache_key","text"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encodePresence(`instructions`, "instructions", nullable: false)
        try container.encodePresence(`maxOutputTokens`, "max_output_tokens", nullable: false)
        try container.encodePresence(`reasoning`, "reasoning", nullable: false)
        try container.encodePresence(`tools`, "tools", nullable: false)
        try container.encodePresence(`toolChoice`, "tool_choice", nullable: false)
        try container.encodePresence(`parallelToolCalls`, "parallel_tool_calls", nullable: false)
        try container.encodePresence(`stream`, "stream", nullable: false)
        try container.encodePresence(`store`, "store", nullable: false)
        try container.encodePresence(`include`, "include", nullable: false)
        try container.encodePresence(`promptCacheKey`, "prompt_cache_key", nullable: true)
        try container.encodePresence(`text`, "text", nullable: false)
    }
}

public enum OpenAIResponsesToolType: String, Codable, Sendable, Equatable {
    case `function` = "function"
}

public struct OpenAIResponsesTool: Codable, Sendable, Equatable {
    public var `type`: OpenAIResponsesToolType
    public var `name`: String
    public var `description`: Presence<String>
    public var `parameters`: [String: JSONValue]
    public var `strict`: Presence<Bool>
    public init(`type`: OpenAIResponsesToolType, `name`: String, `parameters`: [String: JSONValue], `description`: Presence<String> = .omitted, `strict`: Presence<Bool> = .omitted) {
        self.`type` = `type`
        self.`name` = `name`
        self.`description` = `description`
        self.`parameters` = `parameters`
        self.`strict` = `strict`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(OpenAIResponsesToolType.self, forKey: WireKey("type"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`description` = try container.presence(String.self, "description", nullable: false)
        self.`parameters` = try container.decode([String: JSONValue].self, forKey: WireKey("parameters"))
        self.`strict` = try container.presence(Bool.self, "strict", nullable: true)
        let known = Set(["type","name","description","parameters","strict"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesTool: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encodePresence(`description`, "description", nullable: false)
        try container.encode(`parameters`, forKey: WireKey("parameters"))
        try container.encodePresence(`strict`, "strict", nullable: true)
    }
}

public struct OpenAIResponsesUsageInputTokensDetails: Codable, Sendable, Equatable {
    public var `cachedTokens`: Int64
    public init(`cachedTokens`: Int64) {
        self.`cachedTokens` = `cachedTokens`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`cachedTokens` = try container.decode(Int64.self, forKey: WireKey("cached_tokens"))
        let known = Set(["cached_tokens"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesUsageInputTokensDetails: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`cachedTokens`, forKey: WireKey("cached_tokens"))
    }
}

public struct OpenAIResponsesUsageOutputTokensDetails: Codable, Sendable, Equatable {
    public var `reasoningTokens`: Int64
    public init(`reasoningTokens`: Int64) {
        self.`reasoningTokens` = `reasoningTokens`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`reasoningTokens` = try container.decode(Int64.self, forKey: WireKey("reasoning_tokens"))
        let known = Set(["reasoning_tokens"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesUsageOutputTokensDetails: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`reasoningTokens`, forKey: WireKey("reasoning_tokens"))
    }
}

public struct OpenAIResponsesUsage: Codable, Sendable, Equatable {
    public var `inputTokens`: Int64
    public var `outputTokens`: Int64
    public var `totalTokens`: Int64
    public var `inputTokensDetails`: Presence<OpenAIResponsesUsageInputTokensDetails>
    public var `outputTokensDetails`: Presence<OpenAIResponsesUsageOutputTokensDetails>
    public init(`inputTokens`: Int64, `outputTokens`: Int64, `totalTokens`: Int64, `inputTokensDetails`: Presence<OpenAIResponsesUsageInputTokensDetails> = .omitted, `outputTokensDetails`: Presence<OpenAIResponsesUsageOutputTokensDetails> = .omitted) {
        self.`inputTokens` = `inputTokens`
        self.`outputTokens` = `outputTokens`
        self.`totalTokens` = `totalTokens`
        self.`inputTokensDetails` = `inputTokensDetails`
        self.`outputTokensDetails` = `outputTokensDetails`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`inputTokens` = try container.decode(Int64.self, forKey: WireKey("input_tokens"))
        self.`outputTokens` = try container.decode(Int64.self, forKey: WireKey("output_tokens"))
        self.`totalTokens` = try container.decode(Int64.self, forKey: WireKey("total_tokens"))
        self.`inputTokensDetails` = try container.presence(OpenAIResponsesUsageInputTokensDetails.self, "input_tokens_details", nullable: false)
        self.`outputTokensDetails` = try container.presence(OpenAIResponsesUsageOutputTokensDetails.self, "output_tokens_details", nullable: false)
        let known = Set(["input_tokens","output_tokens","total_tokens","input_tokens_details","output_tokens_details"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAIResponsesUsage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`inputTokens`, forKey: WireKey("input_tokens"))
        try container.encode(`outputTokens`, forKey: WireKey("output_tokens"))
        try container.encode(`totalTokens`, forKey: WireKey("total_tokens"))
        try container.encodePresence(`inputTokensDetails`, "input_tokens_details", nullable: false)
        try container.encodePresence(`outputTokensDetails`, "output_tokens_details", nullable: false)
    }
}

public enum OpenAITranscriptionRequestResponseFormat: String, Codable, Sendable, Equatable {
    case `json` = "json"
}

public struct OpenAITranscriptionRequest: Codable, Sendable, Equatable {
    public var `model`: String
    public var `file`: String
    public var `responseFormat`: Presence<OpenAITranscriptionRequestResponseFormat>
    public init(`model`: String, `file`: String, `responseFormat`: Presence<OpenAITranscriptionRequestResponseFormat> = .omitted) {
        self.`model` = `model`
        self.`file` = `file`
        self.`responseFormat` = `responseFormat`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`file` = try container.decode(String.self, forKey: WireKey("file"))
        self.`responseFormat` = try container.presence(OpenAITranscriptionRequestResponseFormat.self, "response_format", nullable: false)
        let known = Set(["model","file","response_format"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("OpenAITranscriptionRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`file`, forKey: WireKey("file"))
        try container.encodePresence(`responseFormat`, "response_format", nullable: false)
    }
}

public struct PriceTokenRange: Codable, Sendable, Equatable {
    public var `minimum`: String
    public var `maximumExclusive`: String
    public var `unresolvedReason`: String
    public init(`minimum`: String, `maximumExclusive`: String, `unresolvedReason`: String) {
        self.`minimum` = `minimum`
        self.`maximumExclusive` = `maximumExclusive`
        self.`unresolvedReason` = `unresolvedReason`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`minimum` = try container.decode(String.self, forKey: WireKey("minimum"))
        self.`maximumExclusive` = try container.decode(String.self, forKey: WireKey("maximum_exclusive"))
        self.`unresolvedReason` = try container.decode(String.self, forKey: WireKey("unresolved_reason"))
        let known = Set(["minimum","maximum_exclusive","unresolved_reason"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PriceTokenRange: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`minimum`, forKey: WireKey("minimum"))
        try container.encode(`maximumExclusive`, forKey: WireKey("maximum_exclusive"))
        try container.encode(`unresolvedReason`, forKey: WireKey("unresolved_reason"))
    }
}

public enum PronunciationDictionaryInputRulesItemVariant1Type: String, Codable, Sendable, Equatable {
    case `alias` = "alias"
}

public struct PronunciationDictionaryInputRulesItemVariant1: Codable, Sendable, Equatable {
    public var `type`: PronunciationDictionaryInputRulesItemVariant1Type
    public var `stringToReplace`: String
    public var `alias`: String
    public init(`type`: PronunciationDictionaryInputRulesItemVariant1Type, `stringToReplace`: String, `alias`: String) {
        self.`type` = `type`
        self.`stringToReplace` = `stringToReplace`
        self.`alias` = `alias`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(PronunciationDictionaryInputRulesItemVariant1Type.self, forKey: WireKey("type"))
        self.`stringToReplace` = try container.decode(String.self, forKey: WireKey("string_to_replace"))
        self.`alias` = try container.decode(String.self, forKey: WireKey("alias"))
        let known = Set(["type","string_to_replace","alias"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PronunciationDictionaryInputRulesItemVariant1: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`stringToReplace`, forKey: WireKey("string_to_replace"))
        try container.encode(`alias`, forKey: WireKey("alias"))
    }
}

public enum PronunciationDictionaryInputRulesItemVariant2Type: String, Codable, Sendable, Equatable {
    case `phoneme` = "phoneme"
}

public struct PronunciationDictionaryInputRulesItemVariant2: Codable, Sendable, Equatable {
    public var `type`: PronunciationDictionaryInputRulesItemVariant2Type
    public var `stringToReplace`: String
    public var `phoneme`: String
    public var `alphabet`: String
    public init(`type`: PronunciationDictionaryInputRulesItemVariant2Type, `stringToReplace`: String, `phoneme`: String, `alphabet`: String) {
        self.`type` = `type`
        self.`stringToReplace` = `stringToReplace`
        self.`phoneme` = `phoneme`
        self.`alphabet` = `alphabet`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(PronunciationDictionaryInputRulesItemVariant2Type.self, forKey: WireKey("type"))
        self.`stringToReplace` = try container.decode(String.self, forKey: WireKey("string_to_replace"))
        self.`phoneme` = try container.decode(String.self, forKey: WireKey("phoneme"))
        self.`alphabet` = try container.decode(String.self, forKey: WireKey("alphabet"))
        let known = Set(["type","string_to_replace","phoneme","alphabet"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PronunciationDictionaryInputRulesItemVariant2: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`stringToReplace`, forKey: WireKey("string_to_replace"))
        try container.encode(`phoneme`, forKey: WireKey("phoneme"))
        try container.encode(`alphabet`, forKey: WireKey("alphabet"))
    }
}

public indirect enum PronunciationDictionaryInputRulesItem: Codable, Sendable, Equatable {
    case `variant1`(PronunciationDictionaryInputRulesItemVariant1)
    case `variant2`(PronunciationDictionaryInputRulesItemVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? PronunciationDictionaryInputRulesItemVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? PronunciationDictionaryInputRulesItemVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("PronunciationDictionaryInputRulesItem: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct PronunciationDictionaryInput: Codable, Sendable, Equatable {
    public var `name`: String
    public var `description`: Presence<String>
    public var `rules`: [PronunciationDictionaryInputRulesItem]
    public init(`name`: String, `rules`: [PronunciationDictionaryInputRulesItem], `description`: Presence<String> = .omitted) {
        self.`name` = `name`
        self.`description` = `description`
        self.`rules` = `rules`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`description` = try container.presence(String.self, "description", nullable: true)
        self.`rules` = try container.decode([PronunciationDictionaryInputRulesItem].self, forKey: WireKey("rules"))
        let known = Set(["name","description","rules"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PronunciationDictionaryInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encodePresence(`description`, "description", nullable: true)
        try container.encode(`rules`, forKey: WireKey("rules"))
    }
}

public enum ProviderAccountVariant1BillingType: String, Codable, Sendable, Equatable {
    case `wallet` = "wallet"
}

public struct ProviderAccountVariant1: Codable, Sendable, Equatable {
    public var `billingType`: Presence<ProviderAccountVariant1BillingType>
    public var `wallet`: Presence<[String: JSONValue]>
    public var `subscription`: Presence<JSONNull>
    public var `usageBased`: Presence<JSONNull>
    public var additionalProperties: [String: JSONValue]
    public init(`billingType`: Presence<ProviderAccountVariant1BillingType> = .omitted, `wallet`: Presence<[String: JSONValue]> = .omitted, `subscription`: Presence<JSONNull> = .omitted, `usageBased`: Presence<JSONNull> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`billingType` = `billingType`
        self.`wallet` = `wallet`
        self.`subscription` = `subscription`
        self.`usageBased` = `usageBased`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`billingType` = try container.presence(ProviderAccountVariant1BillingType.self, "billing_type", nullable: false)
        self.`wallet` = try container.presence([String: JSONValue].self, "wallet", nullable: false)
        self.`subscription` = try container.presence(JSONNull.self, "subscription", nullable: true)
        self.`usageBased` = try container.presence(JSONNull.self, "usage_based", nullable: true)
        let known = Set(["billing_type","wallet","subscription","usage_based"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`billingType`, "billing_type", nullable: false)
        try container.encodePresence(`wallet`, "wallet", nullable: false)
        try container.encodePresence(`subscription`, "subscription", nullable: true)
        try container.encodePresence(`usageBased`, "usage_based", nullable: true)
        let known = Set(["billing_type","wallet","subscription","usage_based"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum ProviderAccountVariant2BillingType: String, Codable, Sendable, Equatable {
    case `subscription` = "subscription"
}

public struct ProviderAccountVariant2: Codable, Sendable, Equatable {
    public var `billingType`: Presence<ProviderAccountVariant2BillingType>
    public var `wallet`: Presence<JSONNull>
    public var `subscription`: Presence<[String: JSONValue]>
    public var `usageBased`: Presence<JSONNull>
    public var additionalProperties: [String: JSONValue]
    public init(`billingType`: Presence<ProviderAccountVariant2BillingType> = .omitted, `wallet`: Presence<JSONNull> = .omitted, `subscription`: Presence<[String: JSONValue]> = .omitted, `usageBased`: Presence<JSONNull> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`billingType` = `billingType`
        self.`wallet` = `wallet`
        self.`subscription` = `subscription`
        self.`usageBased` = `usageBased`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`billingType` = try container.presence(ProviderAccountVariant2BillingType.self, "billing_type", nullable: false)
        self.`wallet` = try container.presence(JSONNull.self, "wallet", nullable: true)
        self.`subscription` = try container.presence([String: JSONValue].self, "subscription", nullable: false)
        self.`usageBased` = try container.presence(JSONNull.self, "usage_based", nullable: true)
        let known = Set(["billing_type","wallet","subscription","usage_based"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`billingType`, "billing_type", nullable: false)
        try container.encodePresence(`wallet`, "wallet", nullable: true)
        try container.encodePresence(`subscription`, "subscription", nullable: false)
        try container.encodePresence(`usageBased`, "usage_based", nullable: true)
        let known = Set(["billing_type","wallet","subscription","usage_based"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum ProviderAccountVariant3BillingType: String, Codable, Sendable, Equatable {
    case `usageBased` = "usage_based"
}

public struct ProviderAccountVariant3: Codable, Sendable, Equatable {
    public var `billingType`: Presence<ProviderAccountVariant3BillingType>
    public var `wallet`: Presence<JSONNull>
    public var `subscription`: Presence<JSONNull>
    public var `usageBased`: Presence<[String: JSONValue]>
    public var additionalProperties: [String: JSONValue]
    public init(`billingType`: Presence<ProviderAccountVariant3BillingType> = .omitted, `wallet`: Presence<JSONNull> = .omitted, `subscription`: Presence<JSONNull> = .omitted, `usageBased`: Presence<[String: JSONValue]> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`billingType` = `billingType`
        self.`wallet` = `wallet`
        self.`subscription` = `subscription`
        self.`usageBased` = `usageBased`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`billingType` = try container.presence(ProviderAccountVariant3BillingType.self, "billing_type", nullable: false)
        self.`wallet` = try container.presence(JSONNull.self, "wallet", nullable: true)
        self.`subscription` = try container.presence(JSONNull.self, "subscription", nullable: true)
        self.`usageBased` = try container.presence([String: JSONValue].self, "usage_based", nullable: false)
        let known = Set(["billing_type","wallet","subscription","usage_based"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`billingType`, "billing_type", nullable: false)
        try container.encodePresence(`wallet`, "wallet", nullable: true)
        try container.encodePresence(`subscription`, "subscription", nullable: true)
        try container.encodePresence(`usageBased`, "usage_based", nullable: false)
        let known = Set(["billing_type","wallet","subscription","usage_based"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum ProviderAccount: Codable, Sendable, Equatable {
    case `variant1`(ProviderAccountVariant1)
    case `variant2`(ProviderAccountVariant2)
    case `variant3`(ProviderAccountVariant3)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderAccountVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? ProviderAccountVariant2(from: decoder) { self = .`variant2`(value); return }
        if let value = try? ProviderAccountVariant3(from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("ProviderAccount: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public enum ProviderAlignmentOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioAlign` = "audio.align"
}

public struct ProviderAlignmentOperationRequestInput: Codable, Sendable, Equatable {
    public var `audioAssetId`: String
    public var `transcript`: String
    public init(`audioAssetId`: String, `transcript`: String) {
        self.`audioAssetId` = `audioAssetId`
        self.`transcript` = `transcript`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        self.`transcript` = try container.decode(String.self, forKey: WireKey("transcript"))
        let known = Set(["audio_asset_id","transcript"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderAlignmentOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
        try container.encode(`transcript`, forKey: WireKey("transcript"))
    }
}

public struct ProviderAlignmentOperationRequestControls: Codable, Sendable, Equatable {
    public init() {}
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        guard container.allKeys.isEmpty else { throw SDKError.invalidResponse("ProviderAlignmentOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws { _ = encoder.container(keyedBy: WireKey.self) }
}

public struct ProviderAlignmentOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: ProviderAlignmentOperationRequestCapability
    public var `provider`: String
    public var `input`: ProviderAlignmentOperationRequestInput
    public var `controls`: ProviderAlignmentOperationRequestControls
    public init(`capability`: ProviderAlignmentOperationRequestCapability, `provider`: String, `input`: ProviderAlignmentOperationRequestInput, `controls`: ProviderAlignmentOperationRequestControls) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(ProviderAlignmentOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(ProviderAlignmentOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(ProviderAlignmentOperationRequestControls.self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderAlignmentOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public struct ProviderCreditExtensionVariant1: Codable, Sendable, Equatable {
    public var `unlimited`: Presence<Bool>
    public var `value`: Presence<JSONNull>
    public var additionalProperties: [String: JSONValue]
    public init(`unlimited`: Presence<Bool> = .omitted, `value`: Presence<JSONNull> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`unlimited` = `unlimited`
        self.`value` = `value`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`unlimited` = try container.presence(Bool.self, "unlimited", nullable: false)
        self.`value` = try container.presence(JSONNull.self, "value", nullable: true)
        let known = Set(["unlimited","value"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`unlimited`, "unlimited", nullable: false)
        try container.encodePresence(`value`, "value", nullable: true)
        let known = Set(["unlimited","value"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public struct ProviderCreditExtensionVariant2: Codable, Sendable, Equatable {
    public var `unlimited`: Presence<Bool>
    public var `value`: Presence<Int64>
    public var additionalProperties: [String: JSONValue]
    public init(`unlimited`: Presence<Bool> = .omitted, `value`: Presence<Int64> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`unlimited` = `unlimited`
        self.`value` = `value`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`unlimited` = try container.presence(Bool.self, "unlimited", nullable: false)
        self.`value` = try container.presence(Int64.self, "value", nullable: false)
        let known = Set(["unlimited","value"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`unlimited`, "unlimited", nullable: false)
        try container.encodePresence(`value`, "value", nullable: false)
        let known = Set(["unlimited","value"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum ProviderCreditExtension: Codable, Sendable, Equatable {
    case `variant1`(ProviderCreditExtensionVariant1)
    case `variant2`(ProviderCreditExtensionVariant2)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderCreditExtensionVariant1(from: decoder) { self = .`variant1`(value); return }
        if let value = try? ProviderCreditExtensionVariant2(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("ProviderCreditExtension: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public enum ProviderDiagnosticsScope: String, Codable, Sendable, Equatable {
    case `tenant` = "tenant"
}

public struct ProviderDiagnostics: Codable, Sendable, Equatable {
    public var `provider`: String
    public var `scope`: ProviderDiagnosticsScope
    public var `operationsTotal`: Int64
    public var `queued`: Int64
    public var `running`: Int64
    public var `succeeded`: Int64
    public var `failed`: Int64
    public var `cancelled`: Int64
    public var `uncertain`: Int64
    public init(`provider`: String, `scope`: ProviderDiagnosticsScope, `operationsTotal`: Int64, `queued`: Int64, `running`: Int64, `succeeded`: Int64, `failed`: Int64, `cancelled`: Int64, `uncertain`: Int64) {
        self.`provider` = `provider`
        self.`scope` = `scope`
        self.`operationsTotal` = `operationsTotal`
        self.`queued` = `queued`
        self.`running` = `running`
        self.`succeeded` = `succeeded`
        self.`failed` = `failed`
        self.`cancelled` = `cancelled`
        self.`uncertain` = `uncertain`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`scope` = try container.decode(ProviderDiagnosticsScope.self, forKey: WireKey("scope"))
        self.`operationsTotal` = try container.decode(Int64.self, forKey: WireKey("operations_total"))
        self.`queued` = try container.decode(Int64.self, forKey: WireKey("queued"))
        self.`running` = try container.decode(Int64.self, forKey: WireKey("running"))
        self.`succeeded` = try container.decode(Int64.self, forKey: WireKey("succeeded"))
        self.`failed` = try container.decode(Int64.self, forKey: WireKey("failed"))
        self.`cancelled` = try container.decode(Int64.self, forKey: WireKey("cancelled"))
        self.`uncertain` = try container.decode(Int64.self, forKey: WireKey("uncertain"))
        let known = Set(["provider","scope","operations_total","queued","running","succeeded","failed","cancelled","uncertain"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderDiagnostics: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`scope`, forKey: WireKey("scope"))
        try container.encode(`operationsTotal`, forKey: WireKey("operations_total"))
        try container.encode(`queued`, forKey: WireKey("queued"))
        try container.encode(`running`, forKey: WireKey("running"))
        try container.encode(`succeeded`, forKey: WireKey("succeeded"))
        try container.encode(`failed`, forKey: WireKey("failed"))
        try container.encode(`cancelled`, forKey: WireKey("cancelled"))
        try container.encode(`uncertain`, forKey: WireKey("uncertain"))
    }
}

public enum ProviderDictionaryOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioDictionaryCreate` = "audio.dictionary.create"
}

public struct ProviderDictionaryOperationRequestControls: Codable, Sendable, Equatable {
    public init() {}
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        guard container.allKeys.isEmpty else { throw SDKError.invalidResponse("ProviderDictionaryOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws { _ = encoder.container(keyedBy: WireKey.self) }
}

public struct ProviderDictionaryOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: ProviderDictionaryOperationRequestCapability
    public var `provider`: String
    public var `input`: PronunciationDictionaryInput
    public var `controls`: ProviderDictionaryOperationRequestControls
    public init(`capability`: ProviderDictionaryOperationRequestCapability, `provider`: String, `input`: PronunciationDictionaryInput, `controls`: ProviderDictionaryOperationRequestControls) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(ProviderDictionaryOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(PronunciationDictionaryInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(ProviderDictionaryOperationRequestControls.self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderDictionaryOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public enum ProviderErrorEnvelopeErrorCode: String, Codable, Sendable, Equatable {
    case `insufficientFunds` = "insufficient_funds"
    case `financialAdmissionUnavailable` = "financial_admission_unavailable"
    case `hostedAuthorityDenied` = "hosted_authority_denied"
    case `hostedResultExpired` = "hosted_result_expired"
    case `usageJournalConflict` = "usage_journal_conflict"
    case `usageJournalClaimLost` = "usage_journal_claim_lost"
    case `providerError` = "provider_error"
    case `providerMediaLimitExceeded` = "provider_media_limit_exceeded"
    case `providerRateLimited` = "provider_rate_limited"
}

public struct ProviderErrorEnvelopeError: Codable, Sendable, Equatable {
    public var `code`: ProviderErrorEnvelopeErrorCode
    public var `provider`: String
    public var `upstreamStatus`: Nullable<Int64>
    public var `retryable`: Bool
    public var `requestId`: String
    public var `retryAfter`: Nullable<String>
    public init(`code`: ProviderErrorEnvelopeErrorCode, `provider`: String, `upstreamStatus`: Nullable<Int64>, `retryable`: Bool, `requestId`: String, `retryAfter`: Nullable<String>) {
        self.`code` = `code`
        self.`provider` = `provider`
        self.`upstreamStatus` = `upstreamStatus`
        self.`retryable` = `retryable`
        self.`requestId` = `requestId`
        self.`retryAfter` = `retryAfter`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(ProviderErrorEnvelopeErrorCode.self, forKey: WireKey("code"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`upstreamStatus` = try container.decode(Nullable<Int64>.self, forKey: WireKey("upstream_status"))
        self.`retryable` = try container.decode(Bool.self, forKey: WireKey("retryable"))
        self.`requestId` = try container.decode(String.self, forKey: WireKey("request_id"))
        self.`retryAfter` = try container.decode(Nullable<String>.self, forKey: WireKey("retry_after"))
        let known = Set(["code","provider","upstream_status","retryable","request_id","retry_after"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderErrorEnvelopeError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`upstreamStatus`, forKey: WireKey("upstream_status"))
        try container.encode(`retryable`, forKey: WireKey("retryable"))
        try container.encode(`requestId`, forKey: WireKey("request_id"))
        try container.encode(`retryAfter`, forKey: WireKey("retry_after"))
    }
}

public struct ProviderErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: ProviderErrorEnvelopeError
    public init(`error`: ProviderErrorEnvelopeError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(ProviderErrorEnvelopeError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public struct ProviderMetadata: Codable, Sendable, Equatable {
    public var `provider`: String
    public var `models`: [ProviderModelMetadata]
    public init(`provider`: String, `models`: [ProviderModelMetadata]) {
        self.`provider` = `provider`
        self.`models` = `models`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`models` = try container.decode([ProviderModelMetadata].self, forKey: WireKey("models"))
        let known = Set(["provider","models"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderMetadata: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`models`, forKey: WireKey("models"))
    }
}

public struct ProviderModelMetadata: Codable, Sendable, Equatable {
    public var `modelId`: String
    public var `name`: String
    public var `canDoTextToSpeech`: Nullable<Bool>
    public var `canDoVoiceConversion`: Nullable<Bool>
    public var `maximumTextLengthPerRequest`: Nullable<Int64>
    public var `maxCharactersRequestFreeUser`: Nullable<Int64>
    public var `maxCharactersRequestSubscribedUser`: Nullable<Int64>
    public init(`modelId`: String, `name`: String, `canDoTextToSpeech`: Nullable<Bool>, `canDoVoiceConversion`: Nullable<Bool>, `maximumTextLengthPerRequest`: Nullable<Int64>, `maxCharactersRequestFreeUser`: Nullable<Int64>, `maxCharactersRequestSubscribedUser`: Nullable<Int64>) {
        self.`modelId` = `modelId`
        self.`name` = `name`
        self.`canDoTextToSpeech` = `canDoTextToSpeech`
        self.`canDoVoiceConversion` = `canDoVoiceConversion`
        self.`maximumTextLengthPerRequest` = `maximumTextLengthPerRequest`
        self.`maxCharactersRequestFreeUser` = `maxCharactersRequestFreeUser`
        self.`maxCharactersRequestSubscribedUser` = `maxCharactersRequestSubscribedUser`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`modelId` = try container.decode(String.self, forKey: WireKey("model_id"))
        self.`name` = try container.decode(String.self, forKey: WireKey("name"))
        self.`canDoTextToSpeech` = try container.decode(Nullable<Bool>.self, forKey: WireKey("can_do_text_to_speech"))
        self.`canDoVoiceConversion` = try container.decode(Nullable<Bool>.self, forKey: WireKey("can_do_voice_conversion"))
        self.`maximumTextLengthPerRequest` = try container.decode(Nullable<Int64>.self, forKey: WireKey("maximum_text_length_per_request"))
        self.`maxCharactersRequestFreeUser` = try container.decode(Nullable<Int64>.self, forKey: WireKey("max_characters_request_free_user"))
        self.`maxCharactersRequestSubscribedUser` = try container.decode(Nullable<Int64>.self, forKey: WireKey("max_characters_request_subscribed_user"))
        let known = Set(["model_id","name","can_do_text_to_speech","can_do_voice_conversion","maximum_text_length_per_request","max_characters_request_free_user","max_characters_request_subscribed_user"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderModelMetadata: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`modelId`, forKey: WireKey("model_id"))
        try container.encode(`name`, forKey: WireKey("name"))
        try container.encode(`canDoTextToSpeech`, forKey: WireKey("can_do_text_to_speech"))
        try container.encode(`canDoVoiceConversion`, forKey: WireKey("can_do_voice_conversion"))
        try container.encode(`maximumTextLengthPerRequest`, forKey: WireKey("maximum_text_length_per_request"))
        try container.encode(`maxCharactersRequestFreeUser`, forKey: WireKey("max_characters_request_free_user"))
        try container.encode(`maxCharactersRequestSubscribedUser`, forKey: WireKey("max_characters_request_subscribed_user"))
    }
}

public struct ProviderQuotas: Codable, Sendable, Equatable {
    public var `provider`: String
    public var `subscription`: ProviderSubscription
    public init(`provider`: String, `subscription`: ProviderSubscription) {
        self.`provider` = `provider`
        self.`subscription` = `subscription`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`subscription` = try container.decode(ProviderSubscription.self, forKey: WireKey("subscription"))
        let known = Set(["provider","subscription"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderQuotas: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`subscription`, forKey: WireKey("subscription"))
    }
}

public struct ProviderResource: Codable, Sendable, Equatable {
    public var `provider`: String
    public var `kind`: ProviderResourceKind
    public init(`provider`: String, `kind`: ProviderResourceKind) {
        self.`provider` = `provider`
        self.`kind` = `kind`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`kind` = try container.decode(ProviderResourceKind.self, forKey: WireKey("kind"))
        let known = Set(["provider","kind"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderResource: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`kind`, forKey: WireKey("kind"))
    }
}

public enum ProviderResourceKind: String, Codable, Sendable, Equatable {
    case `voices` = "voices"
    case `voiceLibrary` = "voice_library"
    case `history` = "history"
    case `pronunciationDictionaries` = "pronunciation_dictionaries"
    case `metadata` = "metadata"
    case `quotas` = "quotas"
    case `elements` = "elements"
    case `account` = "account"
}

public enum ProviderSpeechConversionOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioSpeechConvert` = "audio.speech.convert"
}

public struct ProviderSpeechConversionOperationRequestInput: Codable, Sendable, Equatable {
    public var `voiceId`: String
    public var `audioAssetId`: String
    public init(`voiceId`: String, `audioAssetId`: String) {
        self.`voiceId` = `voiceId`
        self.`audioAssetId` = `audioAssetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`voiceId` = try container.decode(String.self, forKey: WireKey("voice_id"))
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        let known = Set(["voice_id","audio_asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechConversionOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`voiceId`, forKey: WireKey("voice_id"))
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
    }
}

public enum ProviderSpeechConversionOperationRequestControlsInputFormat: String, Codable, Sendable, Equatable {
    case `other` = "other"
    case `pcmS16le16` = "pcm_s16le_16"
}

public struct ProviderSpeechConversionOperationRequestControls: Codable, Sendable, Equatable {
    public var `inputFormat`: ProviderSpeechConversionOperationRequestControlsInputFormat
    public var `outputFormat`: String
    public var `stability`: Presence<Decimal>
    public var `similarityBoost`: Presence<Decimal>
    public var `style`: Presence<Decimal>
    public var `useSpeakerBoost`: Presence<Bool>
    public var `seed`: Presence<Int64>
    public var `removeBackgroundNoise`: Presence<Bool>
    public init(`inputFormat`: ProviderSpeechConversionOperationRequestControlsInputFormat, `outputFormat`: String, `stability`: Presence<Decimal> = .omitted, `similarityBoost`: Presence<Decimal> = .omitted, `style`: Presence<Decimal> = .omitted, `useSpeakerBoost`: Presence<Bool> = .omitted, `seed`: Presence<Int64> = .omitted, `removeBackgroundNoise`: Presence<Bool> = .omitted) {
        self.`inputFormat` = `inputFormat`
        self.`outputFormat` = `outputFormat`
        self.`stability` = `stability`
        self.`similarityBoost` = `similarityBoost`
        self.`style` = `style`
        self.`useSpeakerBoost` = `useSpeakerBoost`
        self.`seed` = `seed`
        self.`removeBackgroundNoise` = `removeBackgroundNoise`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`inputFormat` = try container.decode(ProviderSpeechConversionOperationRequestControlsInputFormat.self, forKey: WireKey("input_format"))
        self.`outputFormat` = try container.decode(String.self, forKey: WireKey("output_format"))
        self.`stability` = try container.presence(Decimal.self, "stability", nullable: true)
        self.`similarityBoost` = try container.presence(Decimal.self, "similarity_boost", nullable: true)
        self.`style` = try container.presence(Decimal.self, "style", nullable: true)
        self.`useSpeakerBoost` = try container.presence(Bool.self, "use_speaker_boost", nullable: true)
        self.`seed` = try container.presence(Int64.self, "seed", nullable: true)
        self.`removeBackgroundNoise` = try container.presence(Bool.self, "remove_background_noise", nullable: true)
        let known = Set(["input_format","output_format","stability","similarity_boost","style","use_speaker_boost","seed","remove_background_noise"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechConversionOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`inputFormat`, forKey: WireKey("input_format"))
        try container.encode(`outputFormat`, forKey: WireKey("output_format"))
        try container.encodePresence(`stability`, "stability", nullable: true)
        try container.encodePresence(`similarityBoost`, "similarity_boost", nullable: true)
        try container.encodePresence(`style`, "style", nullable: true)
        try container.encodePresence(`useSpeakerBoost`, "use_speaker_boost", nullable: true)
        try container.encodePresence(`seed`, "seed", nullable: true)
        try container.encodePresence(`removeBackgroundNoise`, "remove_background_noise", nullable: true)
    }
}

public struct ProviderSpeechConversionOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: ProviderSpeechConversionOperationRequestCapability
    public var `input`: ProviderSpeechConversionOperationRequestInput
    public var `controls`: ProviderSpeechConversionOperationRequestControls
    public var `provider`: String
    public var `model`: String
    public init(`capability`: ProviderSpeechConversionOperationRequestCapability, `input`: ProviderSpeechConversionOperationRequestInput, `controls`: ProviderSpeechConversionOperationRequestControls, `provider`: String, `model`: String) {
        self.`capability` = `capability`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`provider` = `provider`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(ProviderSpeechConversionOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`input` = try container.decode(ProviderSpeechConversionOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(ProviderSpeechConversionOperationRequestControls.self, forKey: WireKey("controls"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","input","controls","provider","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechConversionOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum ProviderSpeechGenerationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `audioSpeechGenerate` = "audio.speech.generate"
}

public struct ProviderSpeechGenerationOperationRequestInputDictionariesItem: Codable, Sendable, Equatable {
    public var `dictionaryId`: String
    public var `versionId`: String
    public init(`dictionaryId`: String, `versionId`: String) {
        self.`dictionaryId` = `dictionaryId`
        self.`versionId` = `versionId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`dictionaryId` = try container.decode(String.self, forKey: WireKey("dictionary_id"))
        self.`versionId` = try container.decode(String.self, forKey: WireKey("version_id"))
        let known = Set(["dictionary_id","version_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechGenerationOperationRequestInputDictionariesItem: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`dictionaryId`, forKey: WireKey("dictionary_id"))
        try container.encode(`versionId`, forKey: WireKey("version_id"))
    }
}

public struct ProviderSpeechGenerationOperationRequestInput: Codable, Sendable, Equatable {
    public var `text`: String
    public var `voiceId`: String
    public var `previousText`: Presence<String>
    public var `nextText`: Presence<String>
    public var `previousOperationIds`: Presence<[String]>
    public var `nextOperationIds`: Presence<[String]>
    public var `dictionaries`: Presence<[ProviderSpeechGenerationOperationRequestInputDictionariesItem]>
    public init(`text`: String, `voiceId`: String, `previousText`: Presence<String> = .omitted, `nextText`: Presence<String> = .omitted, `previousOperationIds`: Presence<[String]> = .omitted, `nextOperationIds`: Presence<[String]> = .omitted, `dictionaries`: Presence<[ProviderSpeechGenerationOperationRequestInputDictionariesItem]> = .omitted) {
        self.`text` = `text`
        self.`voiceId` = `voiceId`
        self.`previousText` = `previousText`
        self.`nextText` = `nextText`
        self.`previousOperationIds` = `previousOperationIds`
        self.`nextOperationIds` = `nextOperationIds`
        self.`dictionaries` = `dictionaries`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`text` = try container.decode(String.self, forKey: WireKey("text"))
        self.`voiceId` = try container.decode(String.self, forKey: WireKey("voice_id"))
        self.`previousText` = try container.presence(String.self, "previous_text", nullable: true)
        self.`nextText` = try container.presence(String.self, "next_text", nullable: true)
        self.`previousOperationIds` = try container.presence([String].self, "previous_operation_ids", nullable: true)
        self.`nextOperationIds` = try container.presence([String].self, "next_operation_ids", nullable: true)
        self.`dictionaries` = try container.presence([ProviderSpeechGenerationOperationRequestInputDictionariesItem].self, "dictionaries", nullable: true)
        let known = Set(["text","voice_id","previous_text","next_text","previous_operation_ids","next_operation_ids","dictionaries"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechGenerationOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`text`, forKey: WireKey("text"))
        try container.encode(`voiceId`, forKey: WireKey("voice_id"))
        try container.encodePresence(`previousText`, "previous_text", nullable: true)
        try container.encodePresence(`nextText`, "next_text", nullable: true)
        try container.encodePresence(`previousOperationIds`, "previous_operation_ids", nullable: true)
        try container.encodePresence(`nextOperationIds`, "next_operation_ids", nullable: true)
        try container.encodePresence(`dictionaries`, "dictionaries", nullable: true)
    }
}

public enum ProviderSpeechGenerationOperationRequestControlsTextNormalization: String, Codable, Sendable, Equatable {
    case `auto` = "auto"
    case `on` = "on"
    case `off` = "off"
    case `empty` = ""
}

public struct ProviderSpeechGenerationOperationRequestControls: Codable, Sendable, Equatable {
    public var `outputFormat`: String
    public var `timestamps`: Bool
    public var `stability`: Presence<Decimal>
    public var `similarityBoost`: Presence<Decimal>
    public var `style`: Presence<Decimal>
    public var `useSpeakerBoost`: Presence<Bool>
    public var `speed`: Presence<Decimal>
    public var `seed`: Presence<Int64>
    public var `languageCode`: Presence<String>
    public var `textNormalization`: Presence<ProviderSpeechGenerationOperationRequestControlsTextNormalization>
    public var `languageTextNormalization`: Presence<Bool>
    public init(`outputFormat`: String, `timestamps`: Bool, `stability`: Presence<Decimal> = .omitted, `similarityBoost`: Presence<Decimal> = .omitted, `style`: Presence<Decimal> = .omitted, `useSpeakerBoost`: Presence<Bool> = .omitted, `speed`: Presence<Decimal> = .omitted, `seed`: Presence<Int64> = .omitted, `languageCode`: Presence<String> = .omitted, `textNormalization`: Presence<ProviderSpeechGenerationOperationRequestControlsTextNormalization> = .omitted, `languageTextNormalization`: Presence<Bool> = .omitted) {
        self.`outputFormat` = `outputFormat`
        self.`timestamps` = `timestamps`
        self.`stability` = `stability`
        self.`similarityBoost` = `similarityBoost`
        self.`style` = `style`
        self.`useSpeakerBoost` = `useSpeakerBoost`
        self.`speed` = `speed`
        self.`seed` = `seed`
        self.`languageCode` = `languageCode`
        self.`textNormalization` = `textNormalization`
        self.`languageTextNormalization` = `languageTextNormalization`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`outputFormat` = try container.decode(String.self, forKey: WireKey("output_format"))
        self.`timestamps` = try container.decode(Bool.self, forKey: WireKey("timestamps"))
        self.`stability` = try container.presence(Decimal.self, "stability", nullable: true)
        self.`similarityBoost` = try container.presence(Decimal.self, "similarity_boost", nullable: true)
        self.`style` = try container.presence(Decimal.self, "style", nullable: true)
        self.`useSpeakerBoost` = try container.presence(Bool.self, "use_speaker_boost", nullable: true)
        self.`speed` = try container.presence(Decimal.self, "speed", nullable: true)
        self.`seed` = try container.presence(Int64.self, "seed", nullable: true)
        self.`languageCode` = try container.presence(String.self, "language_code", nullable: true)
        self.`textNormalization` = try container.presence(ProviderSpeechGenerationOperationRequestControlsTextNormalization.self, "text_normalization", nullable: true)
        self.`languageTextNormalization` = try container.presence(Bool.self, "language_text_normalization", nullable: true)
        let known = Set(["output_format","timestamps","stability","similarity_boost","style","use_speaker_boost","speed","seed","language_code","text_normalization","language_text_normalization"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechGenerationOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`outputFormat`, forKey: WireKey("output_format"))
        try container.encode(`timestamps`, forKey: WireKey("timestamps"))
        try container.encodePresence(`stability`, "stability", nullable: true)
        try container.encodePresence(`similarityBoost`, "similarity_boost", nullable: true)
        try container.encodePresence(`style`, "style", nullable: true)
        try container.encodePresence(`useSpeakerBoost`, "use_speaker_boost", nullable: true)
        try container.encodePresence(`speed`, "speed", nullable: true)
        try container.encodePresence(`seed`, "seed", nullable: true)
        try container.encodePresence(`languageCode`, "language_code", nullable: true)
        try container.encodePresence(`textNormalization`, "text_normalization", nullable: true)
        try container.encodePresence(`languageTextNormalization`, "language_text_normalization", nullable: true)
    }
}

public struct ProviderSpeechGenerationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: ProviderSpeechGenerationOperationRequestCapability
    public var `input`: ProviderSpeechGenerationOperationRequestInput
    public var `controls`: ProviderSpeechGenerationOperationRequestControls
    public var `provider`: String
    public var `model`: String
    public init(`capability`: ProviderSpeechGenerationOperationRequestCapability, `input`: ProviderSpeechGenerationOperationRequestInput, `controls`: ProviderSpeechGenerationOperationRequestControls, `provider`: String, `model`: String) {
        self.`capability` = `capability`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`provider` = `provider`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(ProviderSpeechGenerationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`input` = try container.decode(ProviderSpeechGenerationOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(ProviderSpeechGenerationOperationRequestControls.self, forKey: WireKey("controls"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","input","controls","provider","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSpeechGenerationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public struct ProviderSubscriptionCurrentOverage: Codable, Sendable, Equatable {
    public var `amount`: String
    public var `currency`: String
    public init(`amount`: String, `currency`: String) {
        self.`amount` = `amount`
        self.`currency` = `currency`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`amount` = try container.decode(String.self, forKey: WireKey("amount"))
        self.`currency` = try container.decode(String.self, forKey: WireKey("currency"))
        let known = Set(["amount","currency"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSubscriptionCurrentOverage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`amount`, forKey: WireKey("amount"))
        try container.encode(`currency`, forKey: WireKey("currency"))
    }
}

public struct ProviderSubscription: Codable, Sendable, Equatable {
    public var `tier`: String
    public var `status`: String
    public var `characterCount`: Int64
    public var `characterLimit`: Int64
    public var `creditExtension`: ProviderCreditExtension
    public var `canExtendCreditLimit`: Bool
    public var `hasOpenInvoices`: Bool
    public var `currency`: Nullable<String>
    public var `nextCharacterCountResetUnix`: Nullable<Int64>
    public var `currentOverage`: Nullable<ProviderSubscriptionCurrentOverage>
    public init(`tier`: String, `status`: String, `characterCount`: Int64, `characterLimit`: Int64, `creditExtension`: ProviderCreditExtension, `canExtendCreditLimit`: Bool, `hasOpenInvoices`: Bool, `currency`: Nullable<String>, `nextCharacterCountResetUnix`: Nullable<Int64>, `currentOverage`: Nullable<ProviderSubscriptionCurrentOverage>) {
        self.`tier` = `tier`
        self.`status` = `status`
        self.`characterCount` = `characterCount`
        self.`characterLimit` = `characterLimit`
        self.`creditExtension` = `creditExtension`
        self.`canExtendCreditLimit` = `canExtendCreditLimit`
        self.`hasOpenInvoices` = `hasOpenInvoices`
        self.`currency` = `currency`
        self.`nextCharacterCountResetUnix` = `nextCharacterCountResetUnix`
        self.`currentOverage` = `currentOverage`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`tier` = try container.decode(String.self, forKey: WireKey("tier"))
        self.`status` = try container.decode(String.self, forKey: WireKey("status"))
        self.`characterCount` = try container.decode(Int64.self, forKey: WireKey("character_count"))
        self.`characterLimit` = try container.decode(Int64.self, forKey: WireKey("character_limit"))
        self.`creditExtension` = try container.decode(ProviderCreditExtension.self, forKey: WireKey("credit_extension"))
        self.`canExtendCreditLimit` = try container.decode(Bool.self, forKey: WireKey("can_extend_credit_limit"))
        self.`hasOpenInvoices` = try container.decode(Bool.self, forKey: WireKey("has_open_invoices"))
        self.`currency` = try container.decode(Nullable<String>.self, forKey: WireKey("currency"))
        self.`nextCharacterCountResetUnix` = try container.decode(Nullable<Int64>.self, forKey: WireKey("next_character_count_reset_unix"))
        self.`currentOverage` = try container.decode(Nullable<ProviderSubscriptionCurrentOverage>.self, forKey: WireKey("current_overage"))
        let known = Set(["tier","status","character_count","character_limit","credit_extension","can_extend_credit_limit","has_open_invoices","currency","next_character_count_reset_unix","current_overage"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProviderSubscription: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`tier`, forKey: WireKey("tier"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`characterCount`, forKey: WireKey("character_count"))
        try container.encode(`characterLimit`, forKey: WireKey("character_limit"))
        try container.encode(`creditExtension`, forKey: WireKey("credit_extension"))
        try container.encode(`canExtendCreditLimit`, forKey: WireKey("can_extend_credit_limit"))
        try container.encode(`hasOpenInvoices`, forKey: WireKey("has_open_invoices"))
        try container.encode(`currency`, forKey: WireKey("currency"))
        try container.encode(`nextCharacterCountResetUnix`, forKey: WireKey("next_character_count_reset_unix"))
        try container.encode(`currentOverage`, forKey: WireKey("current_overage"))
    }
}

public enum ProxyErrorEnvelopeErrorCode: String, Codable, Sendable, Equatable {
    case `invalidRequestTimeout` = "invalid_request_timeout"
    case `requestTimeout` = "request_timeout"
    case `requestMemoryCapacityExceeded` = "request_memory_capacity_exceeded"
}

public struct ProxyErrorEnvelopeError: Codable, Sendable, Equatable {
    public var `code`: ProxyErrorEnvelopeErrorCode
    public var `maxRequestTimeoutSeconds`: Presence<Int64>
    public var `requestTimeoutSeconds`: Presence<Int64>
    public init(`code`: ProxyErrorEnvelopeErrorCode, `maxRequestTimeoutSeconds`: Presence<Int64> = .omitted, `requestTimeoutSeconds`: Presence<Int64> = .omitted) {
        self.`code` = `code`
        self.`maxRequestTimeoutSeconds` = `maxRequestTimeoutSeconds`
        self.`requestTimeoutSeconds` = `requestTimeoutSeconds`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(ProxyErrorEnvelopeErrorCode.self, forKey: WireKey("code"))
        self.`maxRequestTimeoutSeconds` = try container.presence(Int64.self, "max_request_timeout_seconds", nullable: false)
        self.`requestTimeoutSeconds` = try container.presence(Int64.self, "request_timeout_seconds", nullable: false)
        let known = Set(["code","max_request_timeout_seconds","request_timeout_seconds"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProxyErrorEnvelopeError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encodePresence(`maxRequestTimeoutSeconds`, "max_request_timeout_seconds", nullable: false)
        try container.encodePresence(`requestTimeoutSeconds`, "request_timeout_seconds", nullable: false)
    }
}

public struct ProxyErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: ProxyErrorEnvelopeError
    public init(`error`: ProxyErrorEnvelopeError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(ProxyErrorEnvelopeError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ProxyErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum PublicArtifactKind: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `json` = "json"
    case `image` = "image"
    case `audio` = "audio"
    case `video` = "video"
}

public struct PublicCapabilityCatalog: Codable, Sendable, Equatable {
    public var `revision`: String
    public var `operations`: [PublicModelOperation]
    public var `providers`: [PublicProviderCapability]
    public var `publishers`: [PublicModelPublisher]
    public var `families`: [PublicModelFamily]
    public var `models`: [PublicExactModelCapability]
    public var `offerings`: [PublicProviderOffering]
    public var `prices`: [PublicPriceDescriptor]
    public var `counts`: PublicCapabilityCounts
    public var `maxPromptBytes`: Int64
    public var `maxInputAudioBytes`: Int64
    public var `maxRequestTimeoutSeconds`: Int64
    public init(`revision`: String, `operations`: [PublicModelOperation], `providers`: [PublicProviderCapability], `publishers`: [PublicModelPublisher], `families`: [PublicModelFamily], `models`: [PublicExactModelCapability], `offerings`: [PublicProviderOffering], `prices`: [PublicPriceDescriptor], `counts`: PublicCapabilityCounts, `maxPromptBytes`: Int64, `maxInputAudioBytes`: Int64, `maxRequestTimeoutSeconds`: Int64) {
        self.`revision` = `revision`
        self.`operations` = `operations`
        self.`providers` = `providers`
        self.`publishers` = `publishers`
        self.`families` = `families`
        self.`models` = `models`
        self.`offerings` = `offerings`
        self.`prices` = `prices`
        self.`counts` = `counts`
        self.`maxPromptBytes` = `maxPromptBytes`
        self.`maxInputAudioBytes` = `maxInputAudioBytes`
        self.`maxRequestTimeoutSeconds` = `maxRequestTimeoutSeconds`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`revision` = try container.decode(String.self, forKey: WireKey("revision"))
        self.`operations` = try container.decode([PublicModelOperation].self, forKey: WireKey("operations"))
        self.`providers` = try container.decode([PublicProviderCapability].self, forKey: WireKey("providers"))
        self.`publishers` = try container.decode([PublicModelPublisher].self, forKey: WireKey("publishers"))
        self.`families` = try container.decode([PublicModelFamily].self, forKey: WireKey("families"))
        self.`models` = try container.decode([PublicExactModelCapability].self, forKey: WireKey("models"))
        self.`offerings` = try container.decode([PublicProviderOffering].self, forKey: WireKey("offerings"))
        self.`prices` = try container.decode([PublicPriceDescriptor].self, forKey: WireKey("prices"))
        self.`counts` = try container.decode(PublicCapabilityCounts.self, forKey: WireKey("counts"))
        self.`maxPromptBytes` = try container.decode(Int64.self, forKey: WireKey("max_prompt_bytes"))
        self.`maxInputAudioBytes` = try container.decode(Int64.self, forKey: WireKey("max_input_audio_bytes"))
        self.`maxRequestTimeoutSeconds` = try container.decode(Int64.self, forKey: WireKey("max_request_timeout_seconds"))
        let known = Set(["revision","operations","providers","publishers","families","models","offerings","prices","counts","max_prompt_bytes","max_input_audio_bytes","max_request_timeout_seconds"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicCapabilityCatalog: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`revision`, forKey: WireKey("revision"))
        try container.encode(`operations`, forKey: WireKey("operations"))
        try container.encode(`providers`, forKey: WireKey("providers"))
        try container.encode(`publishers`, forKey: WireKey("publishers"))
        try container.encode(`families`, forKey: WireKey("families"))
        try container.encode(`models`, forKey: WireKey("models"))
        try container.encode(`offerings`, forKey: WireKey("offerings"))
        try container.encode(`prices`, forKey: WireKey("prices"))
        try container.encode(`counts`, forKey: WireKey("counts"))
        try container.encode(`maxPromptBytes`, forKey: WireKey("max_prompt_bytes"))
        try container.encode(`maxInputAudioBytes`, forKey: WireKey("max_input_audio_bytes"))
        try container.encode(`maxRequestTimeoutSeconds`, forKey: WireKey("max_request_timeout_seconds"))
    }
}

public struct PublicCapabilityCounts: Codable, Sendable, Equatable {
    public var `providers`: Int64
    public var `modelPublishers`: Int64
    public var `modelFamilies`: Int64
    public var `exactModels`: Int64
    public var `providerOfferings`: Int64
    public init(`providers`: Int64, `modelPublishers`: Int64, `modelFamilies`: Int64, `exactModels`: Int64, `providerOfferings`: Int64) {
        self.`providers` = `providers`
        self.`modelPublishers` = `modelPublishers`
        self.`modelFamilies` = `modelFamilies`
        self.`exactModels` = `exactModels`
        self.`providerOfferings` = `providerOfferings`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`providers` = try container.decode(Int64.self, forKey: WireKey("providers"))
        self.`modelPublishers` = try container.decode(Int64.self, forKey: WireKey("model_publishers"))
        self.`modelFamilies` = try container.decode(Int64.self, forKey: WireKey("model_families"))
        self.`exactModels` = try container.decode(Int64.self, forKey: WireKey("exact_models"))
        self.`providerOfferings` = try container.decode(Int64.self, forKey: WireKey("provider_offerings"))
        let known = Set(["providers","model_publishers","model_families","exact_models","provider_offerings"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicCapabilityCounts: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`providers`, forKey: WireKey("providers"))
        try container.encode(`modelPublishers`, forKey: WireKey("model_publishers"))
        try container.encode(`modelFamilies`, forKey: WireKey("model_families"))
        try container.encode(`exactModels`, forKey: WireKey("exact_models"))
        try container.encode(`providerOfferings`, forKey: WireKey("provider_offerings"))
    }
}

public enum PublicCapabilityDomainsItem: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `decision` = "decision"
    case `transcription` = "transcription"
    case `speech` = "speech"
    case `image` = "image"
    case `video` = "video"
}

public typealias PublicCapabilityDomains = [PublicCapabilityDomainsItem]

public enum PublicCatalogControlKind: String, Codable, Sendable, Equatable {
    case `enum` = "enum"
    case `integer` = "integer"
    case `number` = "number"
    case `boolean` = "boolean"
    case `imageSize` = "image_size"
    case `stringList` = "string_list"
}

public struct PublicCatalogControl: Codable, Sendable, Equatable {
    public var `id`: String
    public var `kind`: PublicCatalogControlKind
    public var `values`: [String]
    public var `minimum`: Nullable<Decimal>
    public var `maximum`: Nullable<Decimal>
    public var `accountDependent`: Bool
    public var `imageSize`: Presence<PublicImageSizeConstraints>
    public init(`id`: String, `kind`: PublicCatalogControlKind, `values`: [String], `minimum`: Nullable<Decimal>, `maximum`: Nullable<Decimal>, `accountDependent`: Bool, `imageSize`: Presence<PublicImageSizeConstraints> = .omitted) {
        self.`id` = `id`
        self.`kind` = `kind`
        self.`values` = `values`
        self.`minimum` = `minimum`
        self.`maximum` = `maximum`
        self.`accountDependent` = `accountDependent`
        self.`imageSize` = `imageSize`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`kind` = try container.decode(PublicCatalogControlKind.self, forKey: WireKey("kind"))
        self.`values` = try container.decode([String].self, forKey: WireKey("values"))
        self.`minimum` = try container.decode(Nullable<Decimal>.self, forKey: WireKey("minimum"))
        self.`maximum` = try container.decode(Nullable<Decimal>.self, forKey: WireKey("maximum"))
        self.`accountDependent` = try container.decode(Bool.self, forKey: WireKey("account_dependent"))
        self.`imageSize` = try container.presence(PublicImageSizeConstraints.self, "image_size", nullable: false)
        let known = Set(["id","kind","values","minimum","maximum","account_dependent","image_size"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicCatalogControl: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`kind`, forKey: WireKey("kind"))
        try container.encode(`values`, forKey: WireKey("values"))
        try container.encode(`minimum`, forKey: WireKey("minimum"))
        try container.encode(`maximum`, forKey: WireKey("maximum"))
        try container.encode(`accountDependent`, forKey: WireKey("account_dependent"))
        try container.encodePresence(`imageSize`, "image_size", nullable: false)
    }
}

public struct PublicCatalogLimit: Codable, Sendable, Equatable {
    public var `id`: String
    public var `value`: Nullable<Int64>
    public var `unit`: String
    public var `accountDependent`: Bool
    public init(`id`: String, `value`: Nullable<Int64>, `unit`: String, `accountDependent`: Bool) {
        self.`id` = `id`
        self.`value` = `value`
        self.`unit` = `unit`
        self.`accountDependent` = `accountDependent`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`value` = try container.decode(Nullable<Int64>.self, forKey: WireKey("value"))
        self.`unit` = try container.decode(String.self, forKey: WireKey("unit"))
        self.`accountDependent` = try container.decode(Bool.self, forKey: WireKey("account_dependent"))
        let known = Set(["id","value","unit","account_dependent"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicCatalogLimit: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`value`, forKey: WireKey("value"))
        try container.encode(`unit`, forKey: WireKey("unit"))
        try container.encode(`accountDependent`, forKey: WireKey("account_dependent"))
    }
}

public enum PublicCatalogMediaLimitMediaType: String, Codable, Sendable, Equatable {
    case `all` = "all"
    case `image` = "image"
    case `audio` = "audio"
}

public enum PublicCatalogMediaLimitTransport: String, Codable, Sendable, Equatable {
    case `any` = "any"
    case `inline` = "inline"
    case `file` = "file"
}

public enum PublicCatalogMediaLimitStatus: String, Codable, Sendable, Equatable {
    case `bounded` = "bounded"
    case `unbounded` = "unbounded"
    case `unknown` = "unknown"
}

public enum PublicCatalogMediaLimitUnit: String, Codable, Sendable, Equatable {
    case `bytes` = "bytes"
    case `files` = "files"
    case `pixels` = "pixels"
}

public enum PublicCatalogMediaLimitScope: String, Codable, Sendable, Equatable {
    case `attachment` = "attachment"
    case `attachmentEncodedBytes` = "attachment_encoded_bytes"
    case `attachmentDataUriBytes` = "attachment_data_uri_bytes"
    case `request` = "request"
    case `requestEncodedBytes` = "request_encoded_bytes"
}

public struct PublicCatalogMediaLimit: Codable, Sendable, Equatable {
    public var `id`: String
    public var `mediaType`: PublicCatalogMediaLimitMediaType
    public var `transport`: PublicCatalogMediaLimitTransport
    public var `status`: PublicCatalogMediaLimitStatus
    public var `value`: Nullable<Int64>
    public var `unit`: PublicCatalogMediaLimitUnit
    public var `scope`: PublicCatalogMediaLimitScope
    public var `source`: String
    public var `lastVerified`: String
    public init(`id`: String, `mediaType`: PublicCatalogMediaLimitMediaType, `transport`: PublicCatalogMediaLimitTransport, `status`: PublicCatalogMediaLimitStatus, `value`: Nullable<Int64>, `unit`: PublicCatalogMediaLimitUnit, `scope`: PublicCatalogMediaLimitScope, `source`: String, `lastVerified`: String) {
        self.`id` = `id`
        self.`mediaType` = `mediaType`
        self.`transport` = `transport`
        self.`status` = `status`
        self.`value` = `value`
        self.`unit` = `unit`
        self.`scope` = `scope`
        self.`source` = `source`
        self.`lastVerified` = `lastVerified`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(String.self, forKey: WireKey("id"))
        self.`mediaType` = try container.decode(PublicCatalogMediaLimitMediaType.self, forKey: WireKey("media_type"))
        self.`transport` = try container.decode(PublicCatalogMediaLimitTransport.self, forKey: WireKey("transport"))
        self.`status` = try container.decode(PublicCatalogMediaLimitStatus.self, forKey: WireKey("status"))
        self.`value` = try container.decode(Nullable<Int64>.self, forKey: WireKey("value"))
        self.`unit` = try container.decode(PublicCatalogMediaLimitUnit.self, forKey: WireKey("unit"))
        self.`scope` = try container.decode(PublicCatalogMediaLimitScope.self, forKey: WireKey("scope"))
        self.`source` = try container.decode(String.self, forKey: WireKey("source"))
        self.`lastVerified` = try container.decode(String.self, forKey: WireKey("last_verified"))
        let known = Set(["id","media_type","transport","status","value","unit","scope","source","last_verified"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicCatalogMediaLimit: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`mediaType`, forKey: WireKey("media_type"))
        try container.encode(`transport`, forKey: WireKey("transport"))
        try container.encode(`status`, forKey: WireKey("status"))
        try container.encode(`value`, forKey: WireKey("value"))
        try container.encode(`unit`, forKey: WireKey("unit"))
        try container.encode(`scope`, forKey: WireKey("scope"))
        try container.encode(`source`, forKey: WireKey("source"))
        try container.encode(`lastVerified`, forKey: WireKey("last_verified"))
    }
}

public enum PublicExactModelCapabilityOperationsItem: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `typedDecision` = "typed_decision"
    case `dictation` = "dictation"
    case `imageGeneration` = "image_generation"
    case `imageEditing` = "image_editing"
    case `videoGeneration` = "video_generation"
    case `audioTranscription` = "audio_transcription"
    case `audioDiarization` = "audio_diarization"
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `subtitleCreation` = "subtitle_creation"
    case `speechGeneration` = "speech_generation"
    case `speechConversion` = "speech_conversion"
    case `voiceExtraction` = "voice_extraction"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public enum PublicExactModelCapabilityMediaInputsItem: String, Codable, Sendable, Equatable {
    case `image` = "image"
    case `audio` = "audio"
}

public enum PublicExactModelCapabilityCapabilitiesItem: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `typedDecision` = "typed_decision"
    case `dictation` = "dictation"
    case `callerTools` = "caller_tools"
    case `structuredOutput` = "structured_output"
    case `webSearch` = "web_search"
    case `imageInput` = "image_input"
    case `audioInput` = "audio_input"
    case `reasoning` = "reasoning"
    case `imageGeneration` = "image_generation"
    case `imageEditing` = "image_editing"
    case `videoGeneration` = "video_generation"
    case `audioTranscription` = "audio_transcription"
    case `audioDiarization` = "audio_diarization"
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `subtitleCreation` = "subtitle_creation"
    case `speechGeneration` = "speech_generation"
    case `speechConversion` = "speech_conversion"
    case `voiceExtraction` = "voice_extraction"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public struct PublicExactModelCapability: Codable, Sendable, Equatable {
    public var `identifier`: String
    public var `publisher`: String
    public var `family`: String
    public var `version`: String
    public var `operations`: [PublicExactModelCapabilityOperationsItem]
    public var `mediaInputs`: [PublicExactModelCapabilityMediaInputsItem]
    public var `capabilities`: [PublicExactModelCapabilityCapabilitiesItem]
    public var `providerOfferings`: [String]
    public var `domains`: PublicCapabilityDomains
    public init(`identifier`: String, `publisher`: String, `family`: String, `version`: String, `operations`: [PublicExactModelCapabilityOperationsItem], `mediaInputs`: [PublicExactModelCapabilityMediaInputsItem], `capabilities`: [PublicExactModelCapabilityCapabilitiesItem], `providerOfferings`: [String], `domains`: PublicCapabilityDomains) {
        self.`identifier` = `identifier`
        self.`publisher` = `publisher`
        self.`family` = `family`
        self.`version` = `version`
        self.`operations` = `operations`
        self.`mediaInputs` = `mediaInputs`
        self.`capabilities` = `capabilities`
        self.`providerOfferings` = `providerOfferings`
        self.`domains` = `domains`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`identifier` = try container.decode(String.self, forKey: WireKey("identifier"))
        self.`publisher` = try container.decode(String.self, forKey: WireKey("publisher"))
        self.`family` = try container.decode(String.self, forKey: WireKey("family"))
        self.`version` = try container.decode(String.self, forKey: WireKey("version"))
        self.`operations` = try container.decode([PublicExactModelCapabilityOperationsItem].self, forKey: WireKey("operations"))
        self.`mediaInputs` = try container.decode([PublicExactModelCapabilityMediaInputsItem].self, forKey: WireKey("media_inputs"))
        self.`capabilities` = try container.decode([PublicExactModelCapabilityCapabilitiesItem].self, forKey: WireKey("capabilities"))
        self.`providerOfferings` = try container.decode([String].self, forKey: WireKey("provider_offerings"))
        self.`domains` = try container.decode(PublicCapabilityDomains.self, forKey: WireKey("domains"))
        let known = Set(["identifier","publisher","family","version","operations","media_inputs","capabilities","provider_offerings","domains"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicExactModelCapability: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`identifier`, forKey: WireKey("identifier"))
        try container.encode(`publisher`, forKey: WireKey("publisher"))
        try container.encode(`family`, forKey: WireKey("family"))
        try container.encode(`version`, forKey: WireKey("version"))
        try container.encode(`operations`, forKey: WireKey("operations"))
        try container.encode(`mediaInputs`, forKey: WireKey("media_inputs"))
        try container.encode(`capabilities`, forKey: WireKey("capabilities"))
        try container.encode(`providerOfferings`, forKey: WireKey("provider_offerings"))
        try container.encode(`domains`, forKey: WireKey("domains"))
    }
}

public struct PublicImageSizeConstraints: Codable, Sendable, Equatable {
    public var `automatic`: Bool
    public var `dimensionMultiple`: Int64
    public var `maximumEdge`: Int64
    public var `minimumPixels`: Int64
    public var `maximumPixels`: Int64
    public var `maximumAspectRatio`: Int64
    public init(`automatic`: Bool, `dimensionMultiple`: Int64, `maximumEdge`: Int64, `minimumPixels`: Int64, `maximumPixels`: Int64, `maximumAspectRatio`: Int64) {
        self.`automatic` = `automatic`
        self.`dimensionMultiple` = `dimensionMultiple`
        self.`maximumEdge` = `maximumEdge`
        self.`minimumPixels` = `minimumPixels`
        self.`maximumPixels` = `maximumPixels`
        self.`maximumAspectRatio` = `maximumAspectRatio`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`automatic` = try container.decode(Bool.self, forKey: WireKey("automatic"))
        self.`dimensionMultiple` = try container.decode(Int64.self, forKey: WireKey("dimension_multiple"))
        self.`maximumEdge` = try container.decode(Int64.self, forKey: WireKey("maximum_edge"))
        self.`minimumPixels` = try container.decode(Int64.self, forKey: WireKey("minimum_pixels"))
        self.`maximumPixels` = try container.decode(Int64.self, forKey: WireKey("maximum_pixels"))
        self.`maximumAspectRatio` = try container.decode(Int64.self, forKey: WireKey("maximum_aspect_ratio"))
        let known = Set(["automatic","dimension_multiple","maximum_edge","minimum_pixels","maximum_pixels","maximum_aspect_ratio"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicImageSizeConstraints: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`automatic`, forKey: WireKey("automatic"))
        try container.encode(`dimensionMultiple`, forKey: WireKey("dimension_multiple"))
        try container.encode(`maximumEdge`, forKey: WireKey("maximum_edge"))
        try container.encode(`minimumPixels`, forKey: WireKey("minimum_pixels"))
        try container.encode(`maximumPixels`, forKey: WireKey("maximum_pixels"))
        try container.encode(`maximumAspectRatio`, forKey: WireKey("maximum_aspect_ratio"))
    }
}

public enum PublicMinimumChargeCurrency: String, Codable, Sendable, Equatable {
    case `uSD` = "USD"
}

public struct PublicMinimumCharge: Codable, Sendable, Equatable {
    public var `currency`: PublicMinimumChargeCurrency
    public var `amount`: ExactNonnegativeDecimal
    public var `unit`: String
    public init(`currency`: PublicMinimumChargeCurrency, `amount`: ExactNonnegativeDecimal, `unit`: String) {
        self.`currency` = `currency`
        self.`amount` = `amount`
        self.`unit` = `unit`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`currency` = try container.decode(PublicMinimumChargeCurrency.self, forKey: WireKey("currency"))
        self.`amount` = try container.decode(ExactNonnegativeDecimal.self, forKey: WireKey("amount"))
        self.`unit` = try container.decode(String.self, forKey: WireKey("unit"))
        let known = Set(["currency","amount","unit"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicMinimumCharge: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`currency`, forKey: WireKey("currency"))
        try container.encode(`amount`, forKey: WireKey("amount"))
        try container.encode(`unit`, forKey: WireKey("unit"))
    }
}

public enum PublicModelFamilyWeightAccess: String, Codable, Sendable, Equatable {
    case `proprietary` = "proprietary"
    case `openWeights` = "open_weights"
}

public struct PublicModelFamily: Codable, Sendable, Equatable {
    public var `identifier`: String
    public var `publisher`: String
    public var `label`: String
    public var `weightAccess`: PublicModelFamilyWeightAccess
    public init(`identifier`: String, `publisher`: String, `label`: String, `weightAccess`: PublicModelFamilyWeightAccess) {
        self.`identifier` = `identifier`
        self.`publisher` = `publisher`
        self.`label` = `label`
        self.`weightAccess` = `weightAccess`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`identifier` = try container.decode(String.self, forKey: WireKey("identifier"))
        self.`publisher` = try container.decode(String.self, forKey: WireKey("publisher"))
        self.`label` = try container.decode(String.self, forKey: WireKey("label"))
        self.`weightAccess` = try container.decode(PublicModelFamilyWeightAccess.self, forKey: WireKey("weight_access"))
        let known = Set(["identifier","publisher","label","weight_access"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicModelFamily: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`identifier`, forKey: WireKey("identifier"))
        try container.encode(`publisher`, forKey: WireKey("publisher"))
        try container.encode(`label`, forKey: WireKey("label"))
        try container.encode(`weightAccess`, forKey: WireKey("weight_access"))
    }
}

public enum PublicModelOperationId: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `typedDecision` = "typed_decision"
    case `dictation` = "dictation"
    case `imageGeneration` = "image_generation"
    case `imageEditing` = "image_editing"
    case `videoGeneration` = "video_generation"
    case `audioTranscription` = "audio_transcription"
    case `audioDiarization` = "audio_diarization"
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `subtitleCreation` = "subtitle_creation"
    case `speechGeneration` = "speech_generation"
    case `speechConversion` = "speech_conversion"
    case `voiceExtraction` = "voice_extraction"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public struct PublicModelOperation: Codable, Sendable, Equatable {
    public var `id`: PublicModelOperationId
    public var `inputArtifacts`: [PublicArtifactKind]
    public var `outputArtifacts`: [PublicArtifactKind]
    public init(`id`: PublicModelOperationId, `inputArtifacts`: [PublicArtifactKind], `outputArtifacts`: [PublicArtifactKind]) {
        self.`id` = `id`
        self.`inputArtifacts` = `inputArtifacts`
        self.`outputArtifacts` = `outputArtifacts`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`id` = try container.decode(PublicModelOperationId.self, forKey: WireKey("id"))
        self.`inputArtifacts` = try container.decode([PublicArtifactKind].self, forKey: WireKey("input_artifacts"))
        self.`outputArtifacts` = try container.decode([PublicArtifactKind].self, forKey: WireKey("output_artifacts"))
        let known = Set(["id","input_artifacts","output_artifacts"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicModelOperation: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`id`, forKey: WireKey("id"))
        try container.encode(`inputArtifacts`, forKey: WireKey("input_artifacts"))
        try container.encode(`outputArtifacts`, forKey: WireKey("output_artifacts"))
    }
}

public struct PublicModelPublisher: Codable, Sendable, Equatable {
    public var `identifier`: String
    public var `label`: String
    public var `modelCount`: Int64
    public init(`identifier`: String, `label`: String, `modelCount`: Int64) {
        self.`identifier` = `identifier`
        self.`label` = `label`
        self.`modelCount` = `modelCount`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`identifier` = try container.decode(String.self, forKey: WireKey("identifier"))
        self.`label` = try container.decode(String.self, forKey: WireKey("label"))
        self.`modelCount` = try container.decode(Int64.self, forKey: WireKey("model_count"))
        let known = Set(["identifier","label","model_count"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicModelPublisher: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`identifier`, forKey: WireKey("identifier"))
        try container.encode(`label`, forKey: WireKey("label"))
        try container.encode(`modelCount`, forKey: WireKey("model_count"))
    }
}

public enum PublicPriceConditionsCacheClass: String, Codable, Sendable, Equatable {
    case `empty` = ""
    case `read` = "read"
    case `write` = "write"
    case `write5m` = "write_5m"
    case `write1h` = "write_1h"
    case `storage` = "storage"
}

public enum PublicPriceConditionsServiceTier: String, Codable, Sendable, Equatable {
    case `empty` = ""
    case `standard` = "standard"
    case `priority` = "priority"
    case `batch` = "batch"
    case `flex` = "flex"
    case `fast` = "fast"
}

public struct PublicPriceConditions: Codable, Sendable, Equatable {
    public var `inputTokens`: PriceTokenRange
    public var `cacheClass`: PublicPriceConditionsCacheClass
    public var `serviceTier`: PublicPriceConditionsServiceTier
    public var `region`: String
    public var `effectiveFrom`: String
    public var `effectiveUntil`: String
    public var `resolution`: String
    public var `generatedAudio`: String
    public var `inputMedia`: String
    public var `outputMedia`: String
    public var `duration`: String
    public var `quantity`: String
    public var `quality`: String
    public var `mode`: String
    public var `apiVersion`: String
    public var `avatarType`: String
    public var `billingMode`: String
    public var `billingOutcome`: String
    public init(`inputTokens`: PriceTokenRange, `cacheClass`: PublicPriceConditionsCacheClass, `serviceTier`: PublicPriceConditionsServiceTier, `region`: String, `effectiveFrom`: String, `effectiveUntil`: String, `resolution`: String, `generatedAudio`: String, `inputMedia`: String, `outputMedia`: String, `duration`: String, `quantity`: String, `quality`: String, `mode`: String, `apiVersion`: String, `avatarType`: String, `billingMode`: String, `billingOutcome`: String) {
        self.`inputTokens` = `inputTokens`
        self.`cacheClass` = `cacheClass`
        self.`serviceTier` = `serviceTier`
        self.`region` = `region`
        self.`effectiveFrom` = `effectiveFrom`
        self.`effectiveUntil` = `effectiveUntil`
        self.`resolution` = `resolution`
        self.`generatedAudio` = `generatedAudio`
        self.`inputMedia` = `inputMedia`
        self.`outputMedia` = `outputMedia`
        self.`duration` = `duration`
        self.`quantity` = `quantity`
        self.`quality` = `quality`
        self.`mode` = `mode`
        self.`apiVersion` = `apiVersion`
        self.`avatarType` = `avatarType`
        self.`billingMode` = `billingMode`
        self.`billingOutcome` = `billingOutcome`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`inputTokens` = try container.decode(PriceTokenRange.self, forKey: WireKey("input_tokens"))
        self.`cacheClass` = try container.decode(PublicPriceConditionsCacheClass.self, forKey: WireKey("cache_class"))
        self.`serviceTier` = try container.decode(PublicPriceConditionsServiceTier.self, forKey: WireKey("service_tier"))
        self.`region` = try container.decode(String.self, forKey: WireKey("region"))
        self.`effectiveFrom` = try container.decode(String.self, forKey: WireKey("effective_from"))
        self.`effectiveUntil` = try container.decode(String.self, forKey: WireKey("effective_until"))
        self.`resolution` = try container.decode(String.self, forKey: WireKey("resolution"))
        self.`generatedAudio` = try container.decode(String.self, forKey: WireKey("generated_audio"))
        self.`inputMedia` = try container.decode(String.self, forKey: WireKey("input_media"))
        self.`outputMedia` = try container.decode(String.self, forKey: WireKey("output_media"))
        self.`duration` = try container.decode(String.self, forKey: WireKey("duration"))
        self.`quantity` = try container.decode(String.self, forKey: WireKey("quantity"))
        self.`quality` = try container.decode(String.self, forKey: WireKey("quality"))
        self.`mode` = try container.decode(String.self, forKey: WireKey("mode"))
        self.`apiVersion` = try container.decode(String.self, forKey: WireKey("api_version"))
        self.`avatarType` = try container.decode(String.self, forKey: WireKey("avatar_type"))
        self.`billingMode` = try container.decode(String.self, forKey: WireKey("billing_mode"))
        self.`billingOutcome` = try container.decode(String.self, forKey: WireKey("billing_outcome"))
        let known = Set(["input_tokens","cache_class","service_tier","region","effective_from","effective_until","resolution","generated_audio","input_media","output_media","duration","quantity","quality","mode","api_version","avatar_type","billing_mode","billing_outcome"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicPriceConditions: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`inputTokens`, forKey: WireKey("input_tokens"))
        try container.encode(`cacheClass`, forKey: WireKey("cache_class"))
        try container.encode(`serviceTier`, forKey: WireKey("service_tier"))
        try container.encode(`region`, forKey: WireKey("region"))
        try container.encode(`effectiveFrom`, forKey: WireKey("effective_from"))
        try container.encode(`effectiveUntil`, forKey: WireKey("effective_until"))
        try container.encode(`resolution`, forKey: WireKey("resolution"))
        try container.encode(`generatedAudio`, forKey: WireKey("generated_audio"))
        try container.encode(`inputMedia`, forKey: WireKey("input_media"))
        try container.encode(`outputMedia`, forKey: WireKey("output_media"))
        try container.encode(`duration`, forKey: WireKey("duration"))
        try container.encode(`quantity`, forKey: WireKey("quantity"))
        try container.encode(`quality`, forKey: WireKey("quality"))
        try container.encode(`mode`, forKey: WireKey("mode"))
        try container.encode(`apiVersion`, forKey: WireKey("api_version"))
        try container.encode(`avatarType`, forKey: WireKey("avatar_type"))
        try container.encode(`billingMode`, forKey: WireKey("billing_mode"))
        try container.encode(`billingOutcome`, forKey: WireKey("billing_outcome"))
    }
}

public enum PublicPriceDescriptorOperation: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `typedDecision` = "typed_decision"
    case `dictation` = "dictation"
    case `imageGeneration` = "image_generation"
    case `imageEditing` = "image_editing"
    case `videoGeneration` = "video_generation"
    case `audioTranscription` = "audio_transcription"
    case `audioDiarization` = "audio_diarization"
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `subtitleCreation` = "subtitle_creation"
    case `speechGeneration` = "speech_generation"
    case `speechConversion` = "speech_conversion"
    case `voiceExtraction` = "voice_extraction"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public struct PublicPriceDescriptor: Codable, Sendable, Equatable {
    public var `provider`: String
    public var `model`: String
    public var `operation`: PublicPriceDescriptorOperation
    public var `available`: Bool
    public var `rates`: [PublicPriceRate]
    public var `minimumCharge`: Nullable<PublicMinimumCharge>
    public var `source`: String
    public var `lastVerified`: String
    public var `unavailableReason`: String
    public init(`provider`: String, `model`: String, `operation`: PublicPriceDescriptorOperation, `available`: Bool, `rates`: [PublicPriceRate], `minimumCharge`: Nullable<PublicMinimumCharge>, `source`: String, `lastVerified`: String, `unavailableReason`: String) {
        self.`provider` = `provider`
        self.`model` = `model`
        self.`operation` = `operation`
        self.`available` = `available`
        self.`rates` = `rates`
        self.`minimumCharge` = `minimumCharge`
        self.`source` = `source`
        self.`lastVerified` = `lastVerified`
        self.`unavailableReason` = `unavailableReason`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`operation` = try container.decode(PublicPriceDescriptorOperation.self, forKey: WireKey("operation"))
        self.`available` = try container.decode(Bool.self, forKey: WireKey("available"))
        self.`rates` = try container.decode([PublicPriceRate].self, forKey: WireKey("rates"))
        self.`minimumCharge` = try container.decode(Nullable<PublicMinimumCharge>.self, forKey: WireKey("minimum_charge"))
        self.`source` = try container.decode(String.self, forKey: WireKey("source"))
        self.`lastVerified` = try container.decode(String.self, forKey: WireKey("last_verified"))
        self.`unavailableReason` = try container.decode(String.self, forKey: WireKey("unavailable_reason"))
        let known = Set(["provider","model","operation","available","rates","minimum_charge","source","last_verified","unavailable_reason"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicPriceDescriptor: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`operation`, forKey: WireKey("operation"))
        try container.encode(`available`, forKey: WireKey("available"))
        try container.encode(`rates`, forKey: WireKey("rates"))
        try container.encode(`minimumCharge`, forKey: WireKey("minimum_charge"))
        try container.encode(`source`, forKey: WireKey("source"))
        try container.encode(`lastVerified`, forKey: WireKey("last_verified"))
        try container.encode(`unavailableReason`, forKey: WireKey("unavailable_reason"))
    }
}

public enum PublicPriceRateCurrency: String, Codable, Sendable, Equatable {
    case `uSD` = "USD"
}

public struct PublicPriceRate: Codable, Sendable, Equatable {
    public var `component`: String
    public var `currency`: PublicPriceRateCurrency
    public var `rate`: ExactNonnegativeDecimal
    public var `unit`: String
    public var `conditions`: PublicPriceConditions
    public init(`component`: String, `currency`: PublicPriceRateCurrency, `rate`: ExactNonnegativeDecimal, `unit`: String, `conditions`: PublicPriceConditions) {
        self.`component` = `component`
        self.`currency` = `currency`
        self.`rate` = `rate`
        self.`unit` = `unit`
        self.`conditions` = `conditions`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`component` = try container.decode(String.self, forKey: WireKey("component"))
        self.`currency` = try container.decode(PublicPriceRateCurrency.self, forKey: WireKey("currency"))
        self.`rate` = try container.decode(ExactNonnegativeDecimal.self, forKey: WireKey("rate"))
        self.`unit` = try container.decode(String.self, forKey: WireKey("unit"))
        self.`conditions` = try container.decode(PublicPriceConditions.self, forKey: WireKey("conditions"))
        let known = Set(["component","currency","rate","unit","conditions"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicPriceRate: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`component`, forKey: WireKey("component"))
        try container.encode(`currency`, forKey: WireKey("currency"))
        try container.encode(`rate`, forKey: WireKey("rate"))
        try container.encode(`unit`, forKey: WireKey("unit"))
        try container.encode(`conditions`, forKey: WireKey("conditions"))
    }
}

public enum PublicProviderCapabilityCredentialKindsItem: String, Codable, Sendable, Equatable {
    case `apiKey` = "api_key"
    case `deployment` = "deployment"
}

public struct PublicProviderCapability: Codable, Sendable, Equatable {
    public var `services`: [PublicProviderService]
    public var `resources`: [ProviderResourceKind]
    public var `identifier`: String
    public var `label`: String
    public var `credentialKinds`: [PublicProviderCapabilityCredentialKindsItem]
    public init(`services`: [PublicProviderService], `resources`: [ProviderResourceKind], `identifier`: String, `label`: String, `credentialKinds`: [PublicProviderCapabilityCredentialKindsItem]) {
        self.`services` = `services`
        self.`resources` = `resources`
        self.`identifier` = `identifier`
        self.`label` = `label`
        self.`credentialKinds` = `credentialKinds`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`services` = try container.decode([PublicProviderService].self, forKey: WireKey("services"))
        self.`resources` = try container.decode([ProviderResourceKind].self, forKey: WireKey("resources"))
        self.`identifier` = try container.decode(String.self, forKey: WireKey("identifier"))
        self.`label` = try container.decode(String.self, forKey: WireKey("label"))
        self.`credentialKinds` = try container.decode([PublicProviderCapabilityCredentialKindsItem].self, forKey: WireKey("credential_kinds"))
        let known = Set(["services","resources","identifier","label","credential_kinds"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicProviderCapability: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`services`, forKey: WireKey("services"))
        try container.encode(`resources`, forKey: WireKey("resources"))
        try container.encode(`identifier`, forKey: WireKey("identifier"))
        try container.encode(`label`, forKey: WireKey("label"))
        try container.encode(`credentialKinds`, forKey: WireKey("credential_kinds"))
    }
}

public enum PublicProviderOfferingCapabilitiesItem: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `typedDecision` = "typed_decision"
    case `dictation` = "dictation"
    case `callerTools` = "caller_tools"
    case `structuredOutput` = "structured_output"
    case `webSearch` = "web_search"
    case `imageInput` = "image_input"
    case `audioInput` = "audio_input"
    case `reasoning` = "reasoning"
    case `imageGeneration` = "image_generation"
    case `imageEditing` = "image_editing"
    case `videoGeneration` = "video_generation"
    case `audioTranscription` = "audio_transcription"
    case `audioDiarization` = "audio_diarization"
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `subtitleCreation` = "subtitle_creation"
    case `speechGeneration` = "speech_generation"
    case `speechConversion` = "speech_conversion"
    case `voiceExtraction` = "voice_extraction"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public enum PublicProviderOfferingExecutionLifecycle: String, Codable, Sendable, Equatable {
    case `synchronousCompletion` = "synchronous_completion"
    case `pollableResource` = "pollable_resource"
    case `asynchronousJob` = "asynchronous_job"
}

public enum PublicProviderOfferingMediaExecutionLifecycle: String, Codable, Sendable, Equatable {
    case `synchronousCompletion` = "synchronous_completion"
    case `pollableResource` = "pollable_resource"
    case `asynchronousJob` = "asynchronous_job"
}

public struct PublicProviderOffering: Codable, Sendable, Equatable {
    public var `identifier`: String
    public var `provider`: String
    public var `model`: String
    public var `imageMimeTypes`: Presence<[String]>
    public var `capabilities`: [PublicProviderOfferingCapabilitiesItem]
    public var `wireContract`: String
    public var `executionLifecycle`: PublicProviderOfferingExecutionLifecycle
    public var `mediaExecutionLifecycle`: Presence<PublicProviderOfferingMediaExecutionLifecycle>
    public var `outputTokenLimit`: Int64
    public var `reasoningEfforts`: [String]
    public var `controls`: [PublicCatalogControl]
    public var `limits`: [PublicCatalogLimit]
    public var `mediaLimits`: [PublicCatalogMediaLimit]
    public var `domains`: PublicCapabilityDomains
    public init(`identifier`: String, `provider`: String, `model`: String, `capabilities`: [PublicProviderOfferingCapabilitiesItem], `wireContract`: String, `executionLifecycle`: PublicProviderOfferingExecutionLifecycle, `outputTokenLimit`: Int64, `reasoningEfforts`: [String], `controls`: [PublicCatalogControl], `limits`: [PublicCatalogLimit], `mediaLimits`: [PublicCatalogMediaLimit], `domains`: PublicCapabilityDomains, `imageMimeTypes`: Presence<[String]> = .omitted, `mediaExecutionLifecycle`: Presence<PublicProviderOfferingMediaExecutionLifecycle> = .omitted) {
        self.`identifier` = `identifier`
        self.`provider` = `provider`
        self.`model` = `model`
        self.`imageMimeTypes` = `imageMimeTypes`
        self.`capabilities` = `capabilities`
        self.`wireContract` = `wireContract`
        self.`executionLifecycle` = `executionLifecycle`
        self.`mediaExecutionLifecycle` = `mediaExecutionLifecycle`
        self.`outputTokenLimit` = `outputTokenLimit`
        self.`reasoningEfforts` = `reasoningEfforts`
        self.`controls` = `controls`
        self.`limits` = `limits`
        self.`mediaLimits` = `mediaLimits`
        self.`domains` = `domains`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`identifier` = try container.decode(String.self, forKey: WireKey("identifier"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`imageMimeTypes` = try container.presence([String].self, "image_mime_types", nullable: false)
        self.`capabilities` = try container.decode([PublicProviderOfferingCapabilitiesItem].self, forKey: WireKey("capabilities"))
        self.`wireContract` = try container.decode(String.self, forKey: WireKey("wire_contract"))
        self.`executionLifecycle` = try container.decode(PublicProviderOfferingExecutionLifecycle.self, forKey: WireKey("execution_lifecycle"))
        self.`mediaExecutionLifecycle` = try container.presence(PublicProviderOfferingMediaExecutionLifecycle.self, "media_execution_lifecycle", nullable: false)
        self.`outputTokenLimit` = try container.decode(Int64.self, forKey: WireKey("output_token_limit"))
        self.`reasoningEfforts` = try container.decode([String].self, forKey: WireKey("reasoning_efforts"))
        self.`controls` = try container.decode([PublicCatalogControl].self, forKey: WireKey("controls"))
        self.`limits` = try container.decode([PublicCatalogLimit].self, forKey: WireKey("limits"))
        self.`mediaLimits` = try container.decode([PublicCatalogMediaLimit].self, forKey: WireKey("media_limits"))
        self.`domains` = try container.decode(PublicCapabilityDomains.self, forKey: WireKey("domains"))
        let known = Set(["identifier","provider","model","image_mime_types","capabilities","wire_contract","execution_lifecycle","media_execution_lifecycle","output_token_limit","reasoning_efforts","controls","limits","media_limits","domains"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicProviderOffering: undeclared property") }
        if case .value(let value) = self.`imageMimeTypes`, value.contains(where: { $0.unicodeScalars.allSatisfy(\.properties.isWhitespace) }) { throw SDKError.invalidResponse("PublicProviderOffering.image_mime_types must be nonblank") }
    }
    public func encode(to encoder: any Encoder) throws {
        if case .value(let value) = self.`imageMimeTypes`, value.contains(where: { $0.unicodeScalars.allSatisfy(\.properties.isWhitespace) }) { throw SDKError.invalidRequest("PublicProviderOffering.image_mime_types must be nonblank") }
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`identifier`, forKey: WireKey("identifier"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encodePresence(`imageMimeTypes`, "image_mime_types", nullable: false)
        try container.encode(`capabilities`, forKey: WireKey("capabilities"))
        try container.encode(`wireContract`, forKey: WireKey("wire_contract"))
        try container.encode(`executionLifecycle`, forKey: WireKey("execution_lifecycle"))
        try container.encodePresence(`mediaExecutionLifecycle`, "media_execution_lifecycle", nullable: false)
        try container.encode(`outputTokenLimit`, forKey: WireKey("output_token_limit"))
        try container.encode(`reasoningEfforts`, forKey: WireKey("reasoning_efforts"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`limits`, forKey: WireKey("limits"))
        try container.encode(`mediaLimits`, forKey: WireKey("media_limits"))
        try container.encode(`domains`, forKey: WireKey("domains"))
    }
}

public enum PublicProviderServiceOperation: String, Codable, Sendable, Equatable {
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public struct PublicProviderService: Codable, Sendable, Equatable {
    public var `operation`: PublicProviderServiceOperation
    public var `controls`: [PublicCatalogControl]
    public var `limits`: [PublicCatalogLimit]
    public var `price`: PublicServicePrice
    public init(`operation`: PublicProviderServiceOperation, `controls`: [PublicCatalogControl], `limits`: [PublicCatalogLimit], `price`: PublicServicePrice) {
        self.`operation` = `operation`
        self.`controls` = `controls`
        self.`limits` = `limits`
        self.`price` = `price`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`operation` = try container.decode(PublicProviderServiceOperation.self, forKey: WireKey("operation"))
        self.`controls` = try container.decode([PublicCatalogControl].self, forKey: WireKey("controls"))
        self.`limits` = try container.decode([PublicCatalogLimit].self, forKey: WireKey("limits"))
        self.`price` = try container.decode(PublicServicePrice.self, forKey: WireKey("price"))
        let known = Set(["operation","controls","limits","price"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicProviderService: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`operation`, forKey: WireKey("operation"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`limits`, forKey: WireKey("limits"))
        try container.encode(`price`, forKey: WireKey("price"))
    }
}

public enum PublicServicePriceOperation: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `typedDecision` = "typed_decision"
    case `dictation` = "dictation"
    case `imageGeneration` = "image_generation"
    case `imageEditing` = "image_editing"
    case `videoGeneration` = "video_generation"
    case `audioTranscription` = "audio_transcription"
    case `audioDiarization` = "audio_diarization"
    case `audioAlignment` = "audio_alignment"
    case `pronunciationDictionaryCreation` = "pronunciation_dictionary_creation"
    case `subtitleCreation` = "subtitle_creation"
    case `speechGeneration` = "speech_generation"
    case `speechConversion` = "speech_conversion"
    case `voiceExtraction` = "voice_extraction"
    case `videoLipsync` = "video_lipsync"
    case `videoTranslation` = "video_translation"
    case `avatarCreation` = "avatar_creation"
    case `avatarVideoGeneration` = "avatar_video_generation"
}

public struct PublicServicePrice: Codable, Sendable, Equatable {
    public var `operation`: PublicServicePriceOperation
    public var `available`: Bool
    public var `rates`: [PublicPriceRate]
    public var `minimumCharge`: Nullable<PublicMinimumCharge>
    public var `source`: String
    public var `lastVerified`: String
    public var `unavailableReason`: String
    public init(`operation`: PublicServicePriceOperation, `available`: Bool, `rates`: [PublicPriceRate], `minimumCharge`: Nullable<PublicMinimumCharge>, `source`: String, `lastVerified`: String, `unavailableReason`: String) {
        self.`operation` = `operation`
        self.`available` = `available`
        self.`rates` = `rates`
        self.`minimumCharge` = `minimumCharge`
        self.`source` = `source`
        self.`lastVerified` = `lastVerified`
        self.`unavailableReason` = `unavailableReason`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`operation` = try container.decode(PublicServicePriceOperation.self, forKey: WireKey("operation"))
        self.`available` = try container.decode(Bool.self, forKey: WireKey("available"))
        self.`rates` = try container.decode([PublicPriceRate].self, forKey: WireKey("rates"))
        self.`minimumCharge` = try container.decode(Nullable<PublicMinimumCharge>.self, forKey: WireKey("minimum_charge"))
        self.`source` = try container.decode(String.self, forKey: WireKey("source"))
        self.`lastVerified` = try container.decode(String.self, forKey: WireKey("last_verified"))
        self.`unavailableReason` = try container.decode(String.self, forKey: WireKey("unavailable_reason"))
        let known = Set(["operation","available","rates","minimum_charge","source","last_verified","unavailable_reason"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("PublicServicePrice: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`operation`, forKey: WireKey("operation"))
        try container.encode(`available`, forKey: WireKey("available"))
        try container.encode(`rates`, forKey: WireKey("rates"))
        try container.encode(`minimumCharge`, forKey: WireKey("minimum_charge"))
        try container.encode(`source`, forKey: WireKey("source"))
        try container.encode(`lastVerified`, forKey: WireKey("last_verified"))
        try container.encode(`unavailableReason`, forKey: WireKey("unavailable_reason"))
    }
}

public struct StructuredOutput: Codable, Sendable, Equatable {
    public var `schema`: [String: JSONValue]
    public init(`schema`: [String: JSONValue]) {
        self.`schema` = `schema`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`schema` = try container.decode([String: JSONValue].self, forKey: WireKey("schema"))
        let known = Set(["schema"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("StructuredOutput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`schema`, forKey: WireKey("schema"))
    }
}

public enum StructuredRequestErrorCode: String, Codable, Sendable, Equatable {
    case `hostedResultExpired` = "hosted_result_expired"
    case `invalidIdempotencyKey` = "invalid_idempotency_key"
    case `structuredRequestNotFound` = "structured_request_not_found"
    case `structuredRequestIntentConflict` = "structured_request_intent_conflict"
    case `structuredRequestOutcomeUnknown` = "structured_request_outcome_unknown"
    case `structuredRequestFailed` = "structured_request_failed"
    case `structuredRequestInvalid` = "structured_request_invalid"
    case `structuredRequestStoreError` = "structured_request_store_error"
}

public enum StructuredRequestErrorState: String, Codable, Sendable, Equatable {
    case `succeeded` = "succeeded"
    case `failed` = "failed"
    case `uncertain` = "uncertain"
}

public struct StructuredRequestError: Codable, Sendable, Equatable {
    public var `code`: StructuredRequestErrorCode
    public var `state`: Presence<StructuredRequestErrorState>
    public var `cause`: Presence<String>
    public var `proxyRequestId`: Presence<String>
    public init(`code`: StructuredRequestErrorCode, `state`: Presence<StructuredRequestErrorState> = .omitted, `cause`: Presence<String> = .omitted, `proxyRequestId`: Presence<String> = .omitted) {
        self.`code` = `code`
        self.`state` = `state`
        self.`cause` = `cause`
        self.`proxyRequestId` = `proxyRequestId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(StructuredRequestErrorCode.self, forKey: WireKey("code"))
        self.`state` = try container.presence(StructuredRequestErrorState.self, "state", nullable: false)
        self.`cause` = try container.presence(String.self, "cause", nullable: false)
        self.`proxyRequestId` = try container.presence(String.self, "proxy_request_id", nullable: false)
        let known = Set(["code","state","cause","proxy_request_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("StructuredRequestError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
        try container.encodePresence(`state`, "state", nullable: false)
        try container.encodePresence(`cause`, "cause", nullable: false)
        try container.encodePresence(`proxyRequestId`, "proxy_request_id", nullable: false)
    }
}

public struct StructuredRequestErrorEnvelope: Codable, Sendable, Equatable {
    public var `error`: StructuredRequestError
    public init(`error`: StructuredRequestError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(StructuredRequestError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("StructuredRequestErrorEnvelope: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum StructuredRequestStatusState: String, Codable, Sendable, Equatable {
    case `notDispatched` = "not_dispatched"
    case `dispatched` = "dispatched"
}

public struct StructuredRequestStatus: Codable, Sendable, Equatable {
    public var `state`: StructuredRequestStatusState
    public var `proxyRequestId`: String
    public var `startedAt`: String
    public var `updatedAt`: String
    public var `elapsedSeconds`: Int64
    public init(`state`: StructuredRequestStatusState, `proxyRequestId`: String, `startedAt`: String, `updatedAt`: String, `elapsedSeconds`: Int64) {
        self.`state` = `state`
        self.`proxyRequestId` = `proxyRequestId`
        self.`startedAt` = `startedAt`
        self.`updatedAt` = `updatedAt`
        self.`elapsedSeconds` = `elapsedSeconds`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`state` = try container.decode(StructuredRequestStatusState.self, forKey: WireKey("state"))
        self.`proxyRequestId` = try container.decode(String.self, forKey: WireKey("proxy_request_id"))
        self.`startedAt` = try container.decode(String.self, forKey: WireKey("started_at"))
        self.`updatedAt` = try container.decode(String.self, forKey: WireKey("updated_at"))
        self.`elapsedSeconds` = try container.decode(Int64.self, forKey: WireKey("elapsed_seconds"))
        let known = Set(["state","proxy_request_id","started_at","updated_at","elapsed_seconds"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("StructuredRequestStatus: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`proxyRequestId`, forKey: WireKey("proxy_request_id"))
        try container.encode(`startedAt`, forKey: WireKey("started_at"))
        try container.encode(`updatedAt`, forKey: WireKey("updated_at"))
        try container.encode(`elapsedSeconds`, forKey: WireKey("elapsed_seconds"))
    }
}

public enum SurfaceImageGenerationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `imageGenerate` = "image.generate"
}

public struct SurfaceImageGenerationOperationRequestInput: Codable, Sendable, Equatable {
    public var `previousOperationId`: Presence<String>
    public var `prompt`: String
    public init(`prompt`: String, `previousOperationId`: Presence<String> = .omitted) {
        self.`previousOperationId` = `previousOperationId`
        self.`prompt` = `prompt`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`previousOperationId` = try container.presence(String.self, "previous_operation_id", nullable: false)
        self.`prompt` = try container.decode(String.self, forKey: WireKey("prompt"))
        let known = Set(["previous_operation_id","prompt"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("SurfaceImageGenerationOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`previousOperationId`, "previous_operation_id", nullable: false)
        try container.encode(`prompt`, forKey: WireKey("prompt"))
    }
}

public struct SurfaceImageGenerationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: SurfaceImageGenerationOperationRequestCapability
    public var `input`: SurfaceImageGenerationOperationRequestInput
    public var `controls`: ImageGenerationControls
    public var `provider`: String
    public var `model`: String
    public init(`capability`: SurfaceImageGenerationOperationRequestCapability, `input`: SurfaceImageGenerationOperationRequestInput, `controls`: ImageGenerationControls, `provider`: String, `model`: String) {
        self.`capability` = `capability`
        self.`input` = `input`
        self.`controls` = `controls`
        self.`provider` = `provider`
        self.`model` = `model`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(SurfaceImageGenerationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`input` = try container.decode(SurfaceImageGenerationOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(ImageGenerationControls.self, forKey: WireKey("controls"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        let known = Set(["capability","input","controls","provider","model"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("SurfaceImageGenerationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
    }
}

public enum TenantAssetState: String, Codable, Sendable, Equatable {
    case `available` = "available"
}

public struct TenantAsset: Codable, Sendable, Equatable {
    public var `assetId`: String
    public var `mimeType`: String
    public var `sizeBytes`: Int64
    public var `state`: TenantAssetState
    public var `createdAt`: String
    public var `expiresAt`: String
    public init(`assetId`: String, `mimeType`: String, `sizeBytes`: Int64, `state`: TenantAssetState, `createdAt`: String, `expiresAt`: String) {
        self.`assetId` = `assetId`
        self.`mimeType` = `mimeType`
        self.`sizeBytes` = `sizeBytes`
        self.`state` = `state`
        self.`createdAt` = `createdAt`
        self.`expiresAt` = `expiresAt`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`assetId` = try container.decode(String.self, forKey: WireKey("asset_id"))
        self.`mimeType` = try container.decode(String.self, forKey: WireKey("mime_type"))
        self.`sizeBytes` = try container.decode(Int64.self, forKey: WireKey("size_bytes"))
        self.`state` = try container.decode(TenantAssetState.self, forKey: WireKey("state"))
        self.`createdAt` = try container.decode(String.self, forKey: WireKey("created_at"))
        self.`expiresAt` = try container.decode(String.self, forKey: WireKey("expires_at"))
        let known = Set(["asset_id","mime_type","size_bytes","state","created_at","expires_at"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("TenantAsset: undeclared property") }
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidResponse("TenantAsset.mime_type must be nonblank") }
    }
    public func encode(to encoder: any Encoder) throws {
        if self.`mimeType`.unicodeScalars.allSatisfy(\.properties.isWhitespace) { throw SDKError.invalidRequest("TenantAsset.mime_type must be nonblank") }
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`assetId`, forKey: WireKey("asset_id"))
        try container.encode(`mimeType`, forKey: WireKey("mime_type"))
        try container.encode(`sizeBytes`, forKey: WireKey("size_bytes"))
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`createdAt`, forKey: WireKey("created_at"))
        try container.encode(`expiresAt`, forKey: WireKey("expires_at"))
    }
}

public struct TenantIdentity: Codable, Sendable, Equatable {
    public var `tenantId`: String
    public init(`tenantId`: String) {
        self.`tenantId` = `tenantId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`tenantId` = try container.decode(String.self, forKey: WireKey("tenant_id"))
        let known = Set(["tenant_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("TenantIdentity: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`tenantId`, forKey: WireKey("tenant_id"))
    }
}

public struct TokenUsage: Codable, Sendable, Equatable {
    public var `requestTokens`: Int64
    public var `responseTokens`: Int64
    public var `totalTokens`: Int64
    public init(`requestTokens`: Int64, `responseTokens`: Int64, `totalTokens`: Int64) {
        self.`requestTokens` = `requestTokens`
        self.`responseTokens` = `responseTokens`
        self.`totalTokens` = `totalTokens`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`requestTokens` = try container.decode(Int64.self, forKey: WireKey("request_tokens"))
        self.`responseTokens` = try container.decode(Int64.self, forKey: WireKey("response_tokens"))
        self.`totalTokens` = try container.decode(Int64.self, forKey: WireKey("total_tokens"))
        let known = Set(["request_tokens","response_tokens","total_tokens"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("TokenUsage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`requestTokens`, forKey: WireKey("request_tokens"))
        try container.encode(`responseTokens`, forKey: WireKey("response_tokens"))
        try container.encode(`totalTokens`, forKey: WireKey("total_tokens"))
    }
}

public indirect enum TypeSafeAnswer: Codable, Sendable, Equatable {
    case `noul`(TypeSafeNoulAnswer)
    case `choice`(TypeSafeChoiceAnswer)
    case `score`(TypeSafeScoreAnswer)
    case `box`(TypeSafeBoxAnswer)
    public init(from decoder: any Decoder) throws {
        if let value = try? TypeSafeNoulAnswer(from: decoder) { self = .`noul`(value); return }
        if let value = try? TypeSafeChoiceAnswer(from: decoder) { self = .`choice`(value); return }
        if let value = try? TypeSafeScoreAnswer(from: decoder) { self = .`score`(value); return }
        if let value = try? TypeSafeBoxAnswer(from: decoder) { self = .`box`(value); return }
        throw SDKError.invalidResponse("TypeSafeAnswer: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`noul`(let value): try value.encode(to: encoder)
        case .`choice`(let value): try value.encode(to: encoder)
        case .`score`(let value): try value.encode(to: encoder)
        case .`box`(let value): try value.encode(to: encoder)
        }
    }
}

public enum TypeSafeAssetType: String, Codable, Sendable, Equatable {
    case `image` = "image"
}

public enum TypeSafeAssetFormat: String, Codable, Sendable, Equatable {
    case `png` = "png"
    case `jpg` = "jpg"
    case `jpeg` = "jpeg"
}

public struct TypeSafeAsset: Codable, Sendable, Equatable {
    public var `type`: Presence<TypeSafeAssetType>
    public var `format`: Presence<TypeSafeAssetFormat>
    public var `dataBase64`: Presence<String>
    public var `part`: Presence<String>
    public var additionalProperties: [String: JSONValue]
    public init(`type`: Presence<TypeSafeAssetType> = .omitted, `format`: Presence<TypeSafeAssetFormat> = .omitted, `dataBase64`: Presence<String> = .omitted, `part`: Presence<String> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`format` = `format`
        self.`dataBase64` = `dataBase64`
        self.`part` = `part`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.presence(TypeSafeAssetType.self, "type", nullable: false)
        self.`format` = try container.presence(TypeSafeAssetFormat.self, "format", nullable: false)
        self.`dataBase64` = try container.presence(String.self, "data_base64", nullable: false)
        self.`part` = try container.presence(String.self, "part", nullable: false)
        let known = Set(["type","format","data_base64","part"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`type`, "type", nullable: false)
        try container.encodePresence(`format`, "format", nullable: false)
        try container.encodePresence(`dataBase64`, "data_base64", nullable: false)
        try container.encodePresence(`part`, "part", nullable: false)
        let known = Set(["type","format","data_base64","part"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeBoxAnswerType: String, Codable, Sendable, Equatable {
    case `box` = "box"
}

public struct TypeSafeBoxAnswer: Codable, Sendable, Equatable {
    public var `type`: TypeSafeBoxAnswerType
    public var `box`: TypeSafeBoxCoordinates
    public var `confidence`: Nullable<Decimal>
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeBoxAnswerType, `box`: TypeSafeBoxCoordinates, `confidence`: Nullable<Decimal>, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`box` = `box`
        self.`confidence` = `confidence`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeBoxAnswerType.self, forKey: WireKey("type"))
        self.`box` = try container.decode(TypeSafeBoxCoordinates.self, forKey: WireKey("box"))
        self.`confidence` = try container.decode(Nullable<Decimal>.self, forKey: WireKey("confidence"))
        let known = Set(["type","box","confidence"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`box`, forKey: WireKey("box"))
        try container.encode(`confidence`, forKey: WireKey("confidence"))
        let known = Set(["type","box","confidence"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public struct TypeSafeBoxCoordinates: Codable, Sendable, Equatable {
    public var `top`: Decimal
    public var `bottom`: Decimal
    public var `left`: Decimal
    public var `right`: Decimal
    public var additionalProperties: [String: JSONValue]
    public init(`top`: Decimal, `bottom`: Decimal, `left`: Decimal, `right`: Decimal, additionalProperties: [String: JSONValue] = [:]) {
        self.`top` = `top`
        self.`bottom` = `bottom`
        self.`left` = `left`
        self.`right` = `right`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`top` = try container.decode(Decimal.self, forKey: WireKey("top"))
        self.`bottom` = try container.decode(Decimal.self, forKey: WireKey("bottom"))
        self.`left` = try container.decode(Decimal.self, forKey: WireKey("left"))
        self.`right` = try container.decode(Decimal.self, forKey: WireKey("right"))
        let known = Set(["top","bottom","left","right"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`top`, forKey: WireKey("top"))
        try container.encode(`bottom`, forKey: WireKey("bottom"))
        try container.encode(`left`, forKey: WireKey("left"))
        try container.encode(`right`, forKey: WireKey("right"))
        let known = Set(["top","bottom","left","right"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeBoxQuestionType: String, Codable, Sendable, Equatable {
    case `box` = "box"
}

public indirect enum TypeSafeBoxQuestionInstructions: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeBoxQuestionInstructions: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeBoxQuestion: Codable, Sendable, Equatable {
    public var `type`: TypeSafeBoxQuestionType
    public var `instructions`: Presence<TypeSafeBoxQuestionInstructions>
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeBoxQuestionType, `instructions`: Presence<TypeSafeBoxQuestionInstructions> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`instructions` = `instructions`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeBoxQuestionType.self, forKey: WireKey("type"))
        self.`instructions` = try container.presence(TypeSafeBoxQuestionInstructions.self, "instructions", nullable: true)
        let known = Set(["type","instructions"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`instructions`, "instructions", nullable: true)
        let known = Set(["type","instructions"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeChoiceAnswerType: String, Codable, Sendable, Equatable {
    case `choice` = "choice"
}

public struct TypeSafeChoiceAnswer: Codable, Sendable, Equatable {
    public var `type`: TypeSafeChoiceAnswerType
    public var `choice`: String
    public var `confidence`: Decimal
    public var `probabilities`: [String: Decimal]
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeChoiceAnswerType, `choice`: String, `confidence`: Decimal, `probabilities`: [String: Decimal], additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`choice` = `choice`
        self.`confidence` = `confidence`
        self.`probabilities` = `probabilities`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeChoiceAnswerType.self, forKey: WireKey("type"))
        self.`choice` = try container.decode(String.self, forKey: WireKey("choice"))
        self.`confidence` = try container.decode(Decimal.self, forKey: WireKey("confidence"))
        self.`probabilities` = try container.decode([String: Decimal].self, forKey: WireKey("probabilities"))
        let known = Set(["type","choice","confidence","probabilities"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`choice`, forKey: WireKey("choice"))
        try container.encode(`confidence`, forKey: WireKey("confidence"))
        try container.encode(`probabilities`, forKey: WireKey("probabilities"))
        let known = Set(["type","choice","confidence","probabilities"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeChoiceQuestionType: String, Codable, Sendable, Equatable {
    case `choice` = "choice"
}

public indirect enum TypeSafeChoiceQuestionInstructions: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeChoiceQuestionInstructions: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum TypeSafeChoiceQuestionCriteriaValue: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeChoiceQuestionCriteriaValue: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeChoiceQuestion: Codable, Sendable, Equatable {
    public var `type`: TypeSafeChoiceQuestionType
    public var `instructions`: Presence<TypeSafeChoiceQuestionInstructions>
    public var `criteria`: [String: Nullable<TypeSafeChoiceQuestionCriteriaValue>]
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeChoiceQuestionType, `criteria`: [String: Nullable<TypeSafeChoiceQuestionCriteriaValue>], `instructions`: Presence<TypeSafeChoiceQuestionInstructions> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`instructions` = `instructions`
        self.`criteria` = `criteria`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeChoiceQuestionType.self, forKey: WireKey("type"))
        self.`instructions` = try container.presence(TypeSafeChoiceQuestionInstructions.self, "instructions", nullable: true)
        self.`criteria` = try container.decode([String: Nullable<TypeSafeChoiceQuestionCriteriaValue>].self, forKey: WireKey("criteria"))
        let known = Set(["type","instructions","criteria"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`instructions`, "instructions", nullable: true)
        try container.encode(`criteria`, forKey: WireKey("criteria"))
        let known = Set(["type","instructions","criteria"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum TypeSafeHTTPBadRequestErrorDetail: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("TypeSafeHTTPBadRequestErrorDetail: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeHTTPBadRequestError: Codable, Sendable, Equatable {
    public var `detail`: TypeSafeHTTPBadRequestErrorDetail
    public var additionalProperties: [String: JSONValue]
    public init(`detail`: TypeSafeHTTPBadRequestErrorDetail, additionalProperties: [String: JSONValue] = [:]) {
        self.`detail` = `detail`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`detail` = try container.decode(TypeSafeHTTPBadRequestErrorDetail.self, forKey: WireKey("detail"))
        let known = Set(["detail"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`detail`, forKey: WireKey("detail"))
        let known = Set(["detail"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public struct TypeSafeHTTPValidationError: Codable, Sendable, Equatable {
    public var `detail`: Presence<[TypeSafeValidationError]>
    public var additionalProperties: [String: JSONValue]
    public init(`detail`: Presence<[TypeSafeValidationError]> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`detail` = `detail`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`detail` = try container.presence([TypeSafeValidationError].self, "detail", nullable: false)
        let known = Set(["detail"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`detail`, "detail", nullable: false)
        let known = Set(["detail"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeNoulAnswerType: String, Codable, Sendable, Equatable {
    case `noul` = "noul"
}

public struct TypeSafeNoulAnswer: Codable, Sendable, Equatable {
    public var `type`: TypeSafeNoulAnswerType
    public var `noul`: Decimal
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeNoulAnswerType, `noul`: Decimal, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`noul` = `noul`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeNoulAnswerType.self, forKey: WireKey("type"))
        self.`noul` = try container.decode(Decimal.self, forKey: WireKey("noul"))
        let known = Set(["type","noul"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`noul`, forKey: WireKey("noul"))
        let known = Set(["type","noul"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum TypeSafeNoulCriteriaTrue: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeNoulCriteriaTrue: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum TypeSafeNoulCriteriaFalse: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeNoulCriteriaFalse: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeNoulCriteria: Codable, Sendable, Equatable {
    public var `true`: Presence<TypeSafeNoulCriteriaTrue>
    public var `false`: Presence<TypeSafeNoulCriteriaFalse>
    public var additionalProperties: [String: JSONValue]
    public init(`true`: Presence<TypeSafeNoulCriteriaTrue> = .omitted, `false`: Presence<TypeSafeNoulCriteriaFalse> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`true` = `true`
        self.`false` = `false`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`true` = try container.presence(TypeSafeNoulCriteriaTrue.self, "true", nullable: true)
        self.`false` = try container.presence(TypeSafeNoulCriteriaFalse.self, "false", nullable: true)
        let known = Set(["true","false"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`true`, "true", nullable: true)
        try container.encodePresence(`false`, "false", nullable: true)
        let known = Set(["true","false"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeNoulQuestionType: String, Codable, Sendable, Equatable {
    case `noul` = "noul"
}

public indirect enum TypeSafeNoulQuestionInstructions: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeNoulQuestionInstructions: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeNoulQuestion: Codable, Sendable, Equatable {
    public var `type`: TypeSafeNoulQuestionType
    public var `instructions`: Presence<TypeSafeNoulQuestionInstructions>
    public var `criteria`: Presence<TypeSafeNoulCriteria>
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeNoulQuestionType, `instructions`: Presence<TypeSafeNoulQuestionInstructions> = .omitted, `criteria`: Presence<TypeSafeNoulCriteria> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`instructions` = `instructions`
        self.`criteria` = `criteria`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeNoulQuestionType.self, forKey: WireKey("type"))
        self.`instructions` = try container.presence(TypeSafeNoulQuestionInstructions.self, "instructions", nullable: true)
        self.`criteria` = try container.presence(TypeSafeNoulCriteria.self, "criteria", nullable: true)
        let known = Set(["type","instructions","criteria"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`instructions`, "instructions", nullable: true)
        try container.encodePresence(`criteria`, "criteria", nullable: true)
        let known = Set(["type","instructions","criteria"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum TypeSafeQuestion: Codable, Sendable, Equatable {
    case `noul`(TypeSafeNoulQuestion)
    case `choice`(TypeSafeChoiceQuestion)
    case `score`(TypeSafeScoreQuestion)
    case `box`(TypeSafeBoxQuestion)
    public init(from decoder: any Decoder) throws {
        if let value = try? TypeSafeNoulQuestion(from: decoder) { self = .`noul`(value); return }
        if let value = try? TypeSafeChoiceQuestion(from: decoder) { self = .`choice`(value); return }
        if let value = try? TypeSafeScoreQuestion(from: decoder) { self = .`score`(value); return }
        if let value = try? TypeSafeBoxQuestion(from: decoder) { self = .`box`(value); return }
        throw SDKError.invalidResponse("TypeSafeQuestion: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`noul`(let value): try value.encode(to: encoder)
        case .`choice`(let value): try value.encode(to: encoder)
        case .`score`(let value): try value.encode(to: encoder)
        case .`box`(let value): try value.encode(to: encoder)
        }
    }
}

public enum TypeSafeScoreAnswerType: String, Codable, Sendable, Equatable {
    case `score` = "score"
}

public indirect enum TypeSafeScoreAnswerLegendValue: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeScoreAnswerLegendValue: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeScoreAnswer: Codable, Sendable, Equatable {
    public var `type`: TypeSafeScoreAnswerType
    public var `score`: Decimal
    public var `confidence`: Decimal
    public var `legend`: [String: TypeSafeScoreAnswerLegendValue]
    public var `probabilities`: [String: Decimal]
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeScoreAnswerType, `score`: Decimal, `confidence`: Decimal, `legend`: [String: TypeSafeScoreAnswerLegendValue], `probabilities`: [String: Decimal], additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`score` = `score`
        self.`confidence` = `confidence`
        self.`legend` = `legend`
        self.`probabilities` = `probabilities`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeScoreAnswerType.self, forKey: WireKey("type"))
        self.`score` = try container.decode(Decimal.self, forKey: WireKey("score"))
        self.`confidence` = try container.decode(Decimal.self, forKey: WireKey("confidence"))
        self.`legend` = try container.decode([String: TypeSafeScoreAnswerLegendValue].self, forKey: WireKey("legend"))
        self.`probabilities` = try container.decode([String: Decimal].self, forKey: WireKey("probabilities"))
        let known = Set(["type","score","confidence","legend","probabilities"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encode(`score`, forKey: WireKey("score"))
        try container.encode(`confidence`, forKey: WireKey("confidence"))
        try container.encode(`legend`, forKey: WireKey("legend"))
        try container.encode(`probabilities`, forKey: WireKey("probabilities"))
        let known = Set(["type","score","confidence","legend","probabilities"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum TypeSafeScoreQuestionType: String, Codable, Sendable, Equatable {
    case `score` = "score"
}

public indirect enum TypeSafeScoreQuestionInstructions: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeScoreQuestionInstructions: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum TypeSafeScoreQuestionCriteriaItem: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeScoreQuestionCriteriaItem: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeScoreQuestion: Codable, Sendable, Equatable {
    public var `type`: TypeSafeScoreQuestionType
    public var `instructions`: Presence<TypeSafeScoreQuestionInstructions>
    public var `criteria`: [TypeSafeScoreQuestionCriteriaItem]
    public var additionalProperties: [String: JSONValue]
    public init(`type`: TypeSafeScoreQuestionType, `criteria`: [TypeSafeScoreQuestionCriteriaItem], `instructions`: Presence<TypeSafeScoreQuestionInstructions> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`type` = `type`
        self.`instructions` = `instructions`
        self.`criteria` = `criteria`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`type` = try container.decode(TypeSafeScoreQuestionType.self, forKey: WireKey("type"))
        self.`instructions` = try container.presence(TypeSafeScoreQuestionInstructions.self, "instructions", nullable: true)
        self.`criteria` = try container.decode([TypeSafeScoreQuestionCriteriaItem].self, forKey: WireKey("criteria"))
        let known = Set(["type","instructions","criteria"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`instructions`, "instructions", nullable: true)
        try container.encode(`criteria`, forKey: WireKey("criteria"))
        let known = Set(["type","instructions","criteria"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum TypeSafeSystemOneRequestState: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`([String: JSONValue])
    case `variant3`([JSONValue])
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? [String: JSONValue](from: decoder) { self = .`variant2`(value); return }
        if let value = try? [JSONValue](from: decoder) { self = .`variant3`(value); return }
        throw SDKError.invalidResponse("TypeSafeSystemOneRequestState: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        case .`variant3`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeSystemOneRequest: Codable, Sendable, Equatable {
    public var `model`: String
    public var `state`: TypeSafeSystemOneRequestState
    public var `questions`: [String: TypeSafeQuestion]
    public var `assets`: Presence<[String: TypeSafeAsset]>
    public var additionalProperties: [String: JSONValue]
    public init(`model`: String, `state`: TypeSafeSystemOneRequestState, `questions`: [String: TypeSafeQuestion], `assets`: Presence<[String: TypeSafeAsset]> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`model` = `model`
        self.`state` = `state`
        self.`questions` = `questions`
        self.`assets` = `assets`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`state` = try container.decode(TypeSafeSystemOneRequestState.self, forKey: WireKey("state"))
        self.`questions` = try container.decode([String: TypeSafeQuestion].self, forKey: WireKey("questions"))
        self.`assets` = try container.presence([String: TypeSafeAsset].self, "assets", nullable: false)
        let known = Set(["model","state","questions","assets"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`state`, forKey: WireKey("state"))
        try container.encode(`questions`, forKey: WireKey("questions"))
        try container.encodePresence(`assets`, "assets", nullable: false)
        let known = Set(["model","state","questions","assets"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public struct TypeSafeSystemOneResponse: Codable, Sendable, Equatable {
    public var `model`: String
    public var `answers`: [String: TypeSafeAnswer]
    public var `usage`: TypeSafeUsage
    public var additionalProperties: [String: JSONValue]
    public init(`model`: String, `answers`: [String: TypeSafeAnswer], `usage`: TypeSafeUsage, additionalProperties: [String: JSONValue] = [:]) {
        self.`model` = `model`
        self.`answers` = `answers`
        self.`usage` = `usage`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`answers` = try container.decode([String: TypeSafeAnswer].self, forKey: WireKey("answers"))
        self.`usage` = try container.decode(TypeSafeUsage.self, forKey: WireKey("usage"))
        let known = Set(["model","answers","usage"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`answers`, forKey: WireKey("answers"))
        try container.encode(`usage`, forKey: WireKey("usage"))
        let known = Set(["model","answers","usage"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public struct TypeSafeUsage: Codable, Sendable, Equatable {
    public var `inputTokens`: Nullable<Int64>
    public var `outputTokens`: Nullable<Int64>
    public var additionalProperties: [String: JSONValue]
    public init(`inputTokens`: Nullable<Int64>, `outputTokens`: Nullable<Int64>, additionalProperties: [String: JSONValue] = [:]) {
        self.`inputTokens` = `inputTokens`
        self.`outputTokens` = `outputTokens`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`inputTokens` = try container.decode(Nullable<Int64>.self, forKey: WireKey("input_tokens"))
        self.`outputTokens` = try container.decode(Nullable<Int64>.self, forKey: WireKey("output_tokens"))
        let known = Set(["input_tokens","output_tokens"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`inputTokens`, forKey: WireKey("input_tokens"))
        try container.encode(`outputTokens`, forKey: WireKey("output_tokens"))
        let known = Set(["input_tokens","output_tokens"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public indirect enum TypeSafeValidationErrorLocItem: Codable, Sendable, Equatable {
    case `variant1`(String)
    case `variant2`(Int64)
    public init(from decoder: any Decoder) throws {
        if let value = try? String(from: decoder) { self = .`variant1`(value); return }
        if let value = try? Int64(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("TypeSafeValidationErrorLocItem: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`variant1`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public struct TypeSafeValidationError: Codable, Sendable, Equatable {
    public var `loc`: [TypeSafeValidationErrorLocItem]
    public var `msg`: String
    public var `type`: String
    public var `input`: Presence<String>
    public var `ctx`: Presence<[String: JSONValue]>
    public var additionalProperties: [String: JSONValue]
    public init(`loc`: [TypeSafeValidationErrorLocItem], `msg`: String, `type`: String, `input`: Presence<String> = .omitted, `ctx`: Presence<[String: JSONValue]> = .omitted, additionalProperties: [String: JSONValue] = [:]) {
        self.`loc` = `loc`
        self.`msg` = `msg`
        self.`type` = `type`
        self.`input` = `input`
        self.`ctx` = `ctx`
        self.additionalProperties = additionalProperties
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`loc` = try container.decode([TypeSafeValidationErrorLocItem].self, forKey: WireKey("loc"))
        self.`msg` = try container.decode(String.self, forKey: WireKey("msg"))
        self.`type` = try container.decode(String.self, forKey: WireKey("type"))
        self.`input` = try container.presence(String.self, "input", nullable: false)
        self.`ctx` = try container.presence([String: JSONValue].self, "ctx", nullable: false)
        let known = Set(["loc","msg","type","input","ctx"])
        additionalProperties = [:]
        for key in container.allKeys where !known.contains(key.stringValue) { additionalProperties[key.stringValue] = try container.decode(JSONValue.self, forKey: key) }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`loc`, forKey: WireKey("loc"))
        try container.encode(`msg`, forKey: WireKey("msg"))
        try container.encode(`type`, forKey: WireKey("type"))
        try container.encodePresence(`input`, "input", nullable: false)
        try container.encodePresence(`ctx`, "ctx", nullable: false)
        let known = Set(["loc","msg","type","input","ctx"])
        guard additionalProperties.keys.allSatisfy({ !known.contains($0) }) else { throw SDKError.invalidRequest("additional properties overlap declared fields") }
        for (key, value) in additionalProperties { try container.encode(value, forKey: WireKey(key)) }
    }
}

public enum V2AssistantToolMessageRole: String, Codable, Sendable, Equatable {
    case `assistant` = "assistant"
}

public struct V2AssistantToolMessage: Codable, Sendable, Equatable {
    public var `role`: V2AssistantToolMessageRole
    public var `content`: String
    public var `toolCalls`: [ClientFunctionCall]
    public var `order`: Presence<Int64>
    public init(`role`: V2AssistantToolMessageRole, `content`: String, `toolCalls`: [ClientFunctionCall], `order`: Presence<Int64> = .omitted) {
        self.`role` = `role`
        self.`content` = `content`
        self.`toolCalls` = `toolCalls`
        self.`order` = `order`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`role` = try container.decode(V2AssistantToolMessageRole.self, forKey: WireKey("role"))
        self.`content` = try container.decode(String.self, forKey: WireKey("content"))
        self.`toolCalls` = try container.decode([ClientFunctionCall].self, forKey: WireKey("tool_calls"))
        self.`order` = try container.presence(Int64.self, "order", nullable: false)
        let known = Set(["role","content","tool_calls","order"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("V2AssistantToolMessage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
        try container.encode(`toolCalls`, forKey: WireKey("tool_calls"))
        try container.encodePresence(`order`, "order", nullable: false)
    }
}

public indirect enum V2ChatMessage: Codable, Sendable, Equatable {
    case `v2UserChatMessage`(V2UserChatMessage)
    case `v2SystemOrAssistantChatMessage`(V2SystemOrAssistantChatMessage)
    case `v2AssistantToolMessage`(V2AssistantToolMessage)
    case `v2ToolMessage`(V2ToolMessage)
    public init(from decoder: any Decoder) throws {
        if let value = try? V2UserChatMessage(from: decoder) { self = .`v2UserChatMessage`(value); return }
        if let value = try? V2SystemOrAssistantChatMessage(from: decoder) { self = .`v2SystemOrAssistantChatMessage`(value); return }
        if let value = try? V2AssistantToolMessage(from: decoder) { self = .`v2AssistantToolMessage`(value); return }
        if let value = try? V2ToolMessage(from: decoder) { self = .`v2ToolMessage`(value); return }
        throw SDKError.invalidResponse("V2ChatMessage: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`v2UserChatMessage`(let value): try value.encode(to: encoder)
        case .`v2SystemOrAssistantChatMessage`(let value): try value.encode(to: encoder)
        case .`v2AssistantToolMessage`(let value): try value.encode(to: encoder)
        case .`v2ToolMessage`(let value): try value.encode(to: encoder)
        }
    }
}

public struct V2Request: Codable, Sendable, Equatable {
    public var `tools`: Presence<[ClientFunction]>
    public var `toolChoice`: Presence<ClientToolChoice>
    public var `parallelToolCalls`: Presence<Bool>
    public var `messages`: [V2ChatMessage]
    public var `model`: Presence<String>
    public var `webSearch`: Presence<Bool>
    public var `maxTokens`: Presence<Int64>
    public var `reasoningEffort`: Presence<String>
    public var `structuredOutput`: Presence<StructuredOutput>
    public init(`messages`: [V2ChatMessage], `tools`: Presence<[ClientFunction]> = .omitted, `toolChoice`: Presence<ClientToolChoice> = .omitted, `parallelToolCalls`: Presence<Bool> = .omitted, `model`: Presence<String> = .omitted, `webSearch`: Presence<Bool> = .omitted, `maxTokens`: Presence<Int64> = .omitted, `reasoningEffort`: Presence<String> = .omitted, `structuredOutput`: Presence<StructuredOutput> = .omitted) {
        self.`tools` = `tools`
        self.`toolChoice` = `toolChoice`
        self.`parallelToolCalls` = `parallelToolCalls`
        self.`messages` = `messages`
        self.`model` = `model`
        self.`webSearch` = `webSearch`
        self.`maxTokens` = `maxTokens`
        self.`reasoningEffort` = `reasoningEffort`
        self.`structuredOutput` = `structuredOutput`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`tools` = try container.presence([ClientFunction].self, "tools", nullable: false)
        self.`toolChoice` = try container.presence(ClientToolChoice.self, "tool_choice", nullable: false)
        self.`parallelToolCalls` = try container.presence(Bool.self, "parallel_tool_calls", nullable: false)
        self.`messages` = try container.decode([V2ChatMessage].self, forKey: WireKey("messages"))
        self.`model` = try container.presence(String.self, "model", nullable: false)
        self.`webSearch` = try container.presence(Bool.self, "web_search", nullable: false)
        self.`maxTokens` = try container.presence(Int64.self, "max_tokens", nullable: false)
        self.`reasoningEffort` = try container.presence(String.self, "reasoning_effort", nullable: false)
        self.`structuredOutput` = try container.presence(StructuredOutput.self, "structured_output", nullable: false)
        let known = Set(["tools","tool_choice","parallel_tool_calls","messages","model","web_search","max_tokens","reasoning_effort","structured_output"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("V2Request: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encodePresence(`tools`, "tools", nullable: false)
        try container.encodePresence(`toolChoice`, "tool_choice", nullable: false)
        try container.encodePresence(`parallelToolCalls`, "parallel_tool_calls", nullable: false)
        try container.encode(`messages`, forKey: WireKey("messages"))
        try container.encodePresence(`model`, "model", nullable: false)
        try container.encodePresence(`webSearch`, "web_search", nullable: false)
        try container.encodePresence(`maxTokens`, "max_tokens", nullable: false)
        try container.encodePresence(`reasoningEffort`, "reasoning_effort", nullable: false)
        try container.encodePresence(`structuredOutput`, "structured_output", nullable: false)
    }
}

public enum V2SystemOrAssistantChatMessageRole: String, Codable, Sendable, Equatable {
    case `system` = "system"
    case `assistant` = "assistant"
}

public struct V2SystemOrAssistantChatMessage: Codable, Sendable, Equatable {
    public var `role`: V2SystemOrAssistantChatMessageRole
    public var `content`: String
    public var `order`: Presence<Int64>
    public init(`role`: V2SystemOrAssistantChatMessageRole, `content`: String, `order`: Presence<Int64> = .omitted) {
        self.`role` = `role`
        self.`content` = `content`
        self.`order` = `order`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`role` = try container.decode(V2SystemOrAssistantChatMessageRole.self, forKey: WireKey("role"))
        self.`content` = try container.decode(String.self, forKey: WireKey("content"))
        self.`order` = try container.presence(Int64.self, "order", nullable: false)
        let known = Set(["role","content","order"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("V2SystemOrAssistantChatMessage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
        try container.encodePresence(`order`, "order", nullable: false)
    }
}

public enum V2ToolMessageRole: String, Codable, Sendable, Equatable {
    case `tool` = "tool"
}

public struct V2ToolMessage: Codable, Sendable, Equatable {
    public var `role`: V2ToolMessageRole
    public var `content`: String
    public var `toolCallId`: String
    public var `order`: Presence<Int64>
    public init(`role`: V2ToolMessageRole, `content`: String, `toolCallId`: String, `order`: Presence<Int64> = .omitted) {
        self.`role` = `role`
        self.`content` = `content`
        self.`toolCallId` = `toolCallId`
        self.`order` = `order`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`role` = try container.decode(V2ToolMessageRole.self, forKey: WireKey("role"))
        self.`content` = try container.decode(String.self, forKey: WireKey("content"))
        self.`toolCallId` = try container.decode(String.self, forKey: WireKey("tool_call_id"))
        self.`order` = try container.presence(Int64.self, "order", nullable: false)
        let known = Set(["role","content","tool_call_id","order"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("V2ToolMessage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
        try container.encode(`toolCallId`, forKey: WireKey("tool_call_id"))
        try container.encodePresence(`order`, "order", nullable: false)
    }
}

public enum V2UserChatMessageRole: String, Codable, Sendable, Equatable {
    case `user` = "user"
}

public struct V2UserChatMessage: Codable, Sendable, Equatable {
    public var `role`: V2UserChatMessageRole
    public var `content`: String
    public var `attachments`: Presence<[MessageAttachment]>
    public var `order`: Presence<Int64>
    public init(`role`: V2UserChatMessageRole, `content`: String, `attachments`: Presence<[MessageAttachment]> = .omitted, `order`: Presence<Int64> = .omitted) {
        self.`role` = `role`
        self.`content` = `content`
        self.`attachments` = `attachments`
        self.`order` = `order`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`role` = try container.decode(V2UserChatMessageRole.self, forKey: WireKey("role"))
        self.`content` = try container.decode(String.self, forKey: WireKey("content"))
        self.`attachments` = try container.presence([MessageAttachment].self, "attachments", nullable: false)
        self.`order` = try container.presence(Int64.self, "order", nullable: false)
        let known = Set(["role","content","attachments","order"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("V2UserChatMessage: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`role`, forKey: WireKey("role"))
        try container.encode(`content`, forKey: WireKey("content"))
        try container.encodePresence(`attachments`, "attachments", nullable: false)
        try container.encodePresence(`order`, "order", nullable: false)
    }
}

public enum VideoGenerationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `videoGenerate` = "video.generate"
}

public struct VideoGenerationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: VideoGenerationOperationRequestCapability
    public var `input`: [String: JSONValue]
    public var `provider`: String
    public var `model`: String
    public var `controls`: [String: JSONValue]
    public init(`capability`: VideoGenerationOperationRequestCapability, `input`: [String: JSONValue], `provider`: String, `model`: String, `controls`: [String: JSONValue]) {
        self.`capability` = `capability`
        self.`input` = `input`
        self.`provider` = `provider`
        self.`model` = `model`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(VideoGenerationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`input` = try container.decode([String: JSONValue].self, forKey: WireKey("input"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`model` = try container.decode(String.self, forKey: WireKey("model"))
        self.`controls` = try container.decode([String: JSONValue].self, forKey: WireKey("controls"))
        let known = Set(["capability","input","provider","model","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoGenerationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`model`, forKey: WireKey("model"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public enum VideoLipSyncOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `videoLipsync` = "video.lipsync"
}

public struct VideoLipSyncOperationRequestInput: Codable, Sendable, Equatable {
    public var `videoAssetId`: String
    public var `audioAssetId`: String
    public init(`videoAssetId`: String, `audioAssetId`: String) {
        self.`videoAssetId` = `videoAssetId`
        self.`audioAssetId` = `audioAssetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`videoAssetId` = try container.decode(String.self, forKey: WireKey("video_asset_id"))
        self.`audioAssetId` = try container.decode(String.self, forKey: WireKey("audio_asset_id"))
        let known = Set(["video_asset_id","audio_asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoLipSyncOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`videoAssetId`, forKey: WireKey("video_asset_id"))
        try container.encode(`audioAssetId`, forKey: WireKey("audio_asset_id"))
    }
}

public enum VideoLipSyncOperationRequestControlsMode: String, Codable, Sendable, Equatable {
    case `speed` = "speed"
    case `precision` = "precision"
}

public enum VideoLipSyncOperationRequestControlsFpsMode: String, Codable, Sendable, Equatable {
    case `vfr` = "vfr"
    case `cfr` = "cfr"
    case `passthrough` = "passthrough"
}

public struct VideoLipSyncOperationRequestControls: Codable, Sendable, Equatable {
    public var `mode`: VideoLipSyncOperationRequestControlsMode
    public var `title`: Presence<String>
    public var `fpsMode`: Presence<VideoLipSyncOperationRequestControlsFpsMode>
    public var `startTime`: Presence<Decimal>
    public var `endTime`: Presence<Decimal>
    public var `disableMusicTrack`: Presence<Bool>
    public var `enableDynamicDuration`: Presence<Bool>
    public var `enableSpeechEnhancement`: Presence<Bool>
    public var `enableWatermark`: Presence<Bool>
    public var `keepTheSameFormat`: Presence<Bool>
    public init(`mode`: VideoLipSyncOperationRequestControlsMode, `title`: Presence<String> = .omitted, `fpsMode`: Presence<VideoLipSyncOperationRequestControlsFpsMode> = .omitted, `startTime`: Presence<Decimal> = .omitted, `endTime`: Presence<Decimal> = .omitted, `disableMusicTrack`: Presence<Bool> = .omitted, `enableDynamicDuration`: Presence<Bool> = .omitted, `enableSpeechEnhancement`: Presence<Bool> = .omitted, `enableWatermark`: Presence<Bool> = .omitted, `keepTheSameFormat`: Presence<Bool> = .omitted) {
        self.`mode` = `mode`
        self.`title` = `title`
        self.`fpsMode` = `fpsMode`
        self.`startTime` = `startTime`
        self.`endTime` = `endTime`
        self.`disableMusicTrack` = `disableMusicTrack`
        self.`enableDynamicDuration` = `enableDynamicDuration`
        self.`enableSpeechEnhancement` = `enableSpeechEnhancement`
        self.`enableWatermark` = `enableWatermark`
        self.`keepTheSameFormat` = `keepTheSameFormat`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`mode` = try container.decode(VideoLipSyncOperationRequestControlsMode.self, forKey: WireKey("mode"))
        self.`title` = try container.presence(String.self, "title", nullable: false)
        self.`fpsMode` = try container.presence(VideoLipSyncOperationRequestControlsFpsMode.self, "fps_mode", nullable: false)
        self.`startTime` = try container.presence(Decimal.self, "start_time", nullable: false)
        self.`endTime` = try container.presence(Decimal.self, "end_time", nullable: false)
        self.`disableMusicTrack` = try container.presence(Bool.self, "disable_music_track", nullable: false)
        self.`enableDynamicDuration` = try container.presence(Bool.self, "enable_dynamic_duration", nullable: false)
        self.`enableSpeechEnhancement` = try container.presence(Bool.self, "enable_speech_enhancement", nullable: false)
        self.`enableWatermark` = try container.presence(Bool.self, "enable_watermark", nullable: false)
        self.`keepTheSameFormat` = try container.presence(Bool.self, "keep_the_same_format", nullable: false)
        let known = Set(["mode","title","fps_mode","start_time","end_time","disable_music_track","enable_dynamic_duration","enable_speech_enhancement","enable_watermark","keep_the_same_format"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoLipSyncOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`mode`, forKey: WireKey("mode"))
        try container.encodePresence(`title`, "title", nullable: false)
        try container.encodePresence(`fpsMode`, "fps_mode", nullable: false)
        try container.encodePresence(`startTime`, "start_time", nullable: false)
        try container.encodePresence(`endTime`, "end_time", nullable: false)
        try container.encodePresence(`disableMusicTrack`, "disable_music_track", nullable: false)
        try container.encodePresence(`enableDynamicDuration`, "enable_dynamic_duration", nullable: false)
        try container.encodePresence(`enableSpeechEnhancement`, "enable_speech_enhancement", nullable: false)
        try container.encodePresence(`enableWatermark`, "enable_watermark", nullable: false)
        try container.encodePresence(`keepTheSameFormat`, "keep_the_same_format", nullable: false)
    }
}

public struct VideoLipSyncOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: VideoLipSyncOperationRequestCapability
    public var `provider`: String
    public var `input`: VideoLipSyncOperationRequestInput
    public var `controls`: VideoLipSyncOperationRequestControls
    public init(`capability`: VideoLipSyncOperationRequestCapability, `provider`: String, `input`: VideoLipSyncOperationRequestInput, `controls`: VideoLipSyncOperationRequestControls) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(VideoLipSyncOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(VideoLipSyncOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(VideoLipSyncOperationRequestControls.self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoLipSyncOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public enum VideoTranslationOperationRequestCapability: String, Codable, Sendable, Equatable {
    case `videoTranslate` = "video.translate"
}

public struct VideoTranslationOperationRequestInput: Codable, Sendable, Equatable {
    public var `videoAssetId`: String
    public var `audioAssetId`: Presence<String>
    public init(`videoAssetId`: String, `audioAssetId`: Presence<String> = .omitted) {
        self.`videoAssetId` = `videoAssetId`
        self.`audioAssetId` = `audioAssetId`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`videoAssetId` = try container.decode(String.self, forKey: WireKey("video_asset_id"))
        self.`audioAssetId` = try container.presence(String.self, "audio_asset_id", nullable: false)
        let known = Set(["video_asset_id","audio_asset_id"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoTranslationOperationRequestInput: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`videoAssetId`, forKey: WireKey("video_asset_id"))
        try container.encodePresence(`audioAssetId`, "audio_asset_id", nullable: false)
    }
}

public enum VideoTranslationOperationRequestControlsMode: String, Codable, Sendable, Equatable {
    case `speed` = "speed"
    case `precision` = "precision"
}

public enum VideoTranslationOperationRequestControlsFpsMode: String, Codable, Sendable, Equatable {
    case `vfr` = "vfr"
    case `cfr` = "cfr"
    case `passthrough` = "passthrough"
}

public struct VideoTranslationOperationRequestControls: Codable, Sendable, Equatable {
    public var `mode`: VideoTranslationOperationRequestControlsMode
    public var `title`: Presence<String>
    public var `fpsMode`: Presence<VideoTranslationOperationRequestControlsFpsMode>
    public var `startTime`: Presence<Decimal>
    public var `endTime`: Presence<Decimal>
    public var `disableMusicTrack`: Presence<Bool>
    public var `enableDynamicDuration`: Presence<Bool>
    public var `enableSpeechEnhancement`: Presence<Bool>
    public var `enableWatermark`: Presence<Bool>
    public var `keepTheSameFormat`: Presence<Bool>
    public var `outputLanguages`: [String]
    public var `inputLanguage`: Presence<String>
    public var `speakerNum`: Presence<Int64>
    public var `translateAudioOnly`: Presence<Bool>
    public init(`mode`: VideoTranslationOperationRequestControlsMode, `outputLanguages`: [String], `title`: Presence<String> = .omitted, `fpsMode`: Presence<VideoTranslationOperationRequestControlsFpsMode> = .omitted, `startTime`: Presence<Decimal> = .omitted, `endTime`: Presence<Decimal> = .omitted, `disableMusicTrack`: Presence<Bool> = .omitted, `enableDynamicDuration`: Presence<Bool> = .omitted, `enableSpeechEnhancement`: Presence<Bool> = .omitted, `enableWatermark`: Presence<Bool> = .omitted, `keepTheSameFormat`: Presence<Bool> = .omitted, `inputLanguage`: Presence<String> = .omitted, `speakerNum`: Presence<Int64> = .omitted, `translateAudioOnly`: Presence<Bool> = .omitted) {
        self.`mode` = `mode`
        self.`title` = `title`
        self.`fpsMode` = `fpsMode`
        self.`startTime` = `startTime`
        self.`endTime` = `endTime`
        self.`disableMusicTrack` = `disableMusicTrack`
        self.`enableDynamicDuration` = `enableDynamicDuration`
        self.`enableSpeechEnhancement` = `enableSpeechEnhancement`
        self.`enableWatermark` = `enableWatermark`
        self.`keepTheSameFormat` = `keepTheSameFormat`
        self.`outputLanguages` = `outputLanguages`
        self.`inputLanguage` = `inputLanguage`
        self.`speakerNum` = `speakerNum`
        self.`translateAudioOnly` = `translateAudioOnly`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`mode` = try container.decode(VideoTranslationOperationRequestControlsMode.self, forKey: WireKey("mode"))
        self.`title` = try container.presence(String.self, "title", nullable: false)
        self.`fpsMode` = try container.presence(VideoTranslationOperationRequestControlsFpsMode.self, "fps_mode", nullable: false)
        self.`startTime` = try container.presence(Decimal.self, "start_time", nullable: false)
        self.`endTime` = try container.presence(Decimal.self, "end_time", nullable: false)
        self.`disableMusicTrack` = try container.presence(Bool.self, "disable_music_track", nullable: false)
        self.`enableDynamicDuration` = try container.presence(Bool.self, "enable_dynamic_duration", nullable: false)
        self.`enableSpeechEnhancement` = try container.presence(Bool.self, "enable_speech_enhancement", nullable: false)
        self.`enableWatermark` = try container.presence(Bool.self, "enable_watermark", nullable: false)
        self.`keepTheSameFormat` = try container.presence(Bool.self, "keep_the_same_format", nullable: false)
        self.`outputLanguages` = try container.decode([String].self, forKey: WireKey("output_languages"))
        self.`inputLanguage` = try container.presence(String.self, "input_language", nullable: false)
        self.`speakerNum` = try container.presence(Int64.self, "speaker_num", nullable: false)
        self.`translateAudioOnly` = try container.presence(Bool.self, "translate_audio_only", nullable: false)
        let known = Set(["mode","title","fps_mode","start_time","end_time","disable_music_track","enable_dynamic_duration","enable_speech_enhancement","enable_watermark","keep_the_same_format","output_languages","input_language","speaker_num","translate_audio_only"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoTranslationOperationRequestControls: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`mode`, forKey: WireKey("mode"))
        try container.encodePresence(`title`, "title", nullable: false)
        try container.encodePresence(`fpsMode`, "fps_mode", nullable: false)
        try container.encodePresence(`startTime`, "start_time", nullable: false)
        try container.encodePresence(`endTime`, "end_time", nullable: false)
        try container.encodePresence(`disableMusicTrack`, "disable_music_track", nullable: false)
        try container.encodePresence(`enableDynamicDuration`, "enable_dynamic_duration", nullable: false)
        try container.encodePresence(`enableSpeechEnhancement`, "enable_speech_enhancement", nullable: false)
        try container.encodePresence(`enableWatermark`, "enable_watermark", nullable: false)
        try container.encodePresence(`keepTheSameFormat`, "keep_the_same_format", nullable: false)
        try container.encode(`outputLanguages`, forKey: WireKey("output_languages"))
        try container.encodePresence(`inputLanguage`, "input_language", nullable: false)
        try container.encodePresence(`speakerNum`, "speaker_num", nullable: false)
        try container.encodePresence(`translateAudioOnly`, "translate_audio_only", nullable: false)
    }
}

public struct VideoTranslationOperationRequest: Codable, Sendable, Equatable {
    public var `capability`: VideoTranslationOperationRequestCapability
    public var `provider`: String
    public var `input`: VideoTranslationOperationRequestInput
    public var `controls`: VideoTranslationOperationRequestControls
    public init(`capability`: VideoTranslationOperationRequestCapability, `provider`: String, `input`: VideoTranslationOperationRequestInput, `controls`: VideoTranslationOperationRequestControls) {
        self.`capability` = `capability`
        self.`provider` = `provider`
        self.`input` = `input`
        self.`controls` = `controls`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`capability` = try container.decode(VideoTranslationOperationRequestCapability.self, forKey: WireKey("capability"))
        self.`provider` = try container.decode(String.self, forKey: WireKey("provider"))
        self.`input` = try container.decode(VideoTranslationOperationRequestInput.self, forKey: WireKey("input"))
        self.`controls` = try container.decode(VideoTranslationOperationRequestControls.self, forKey: WireKey("controls"))
        let known = Set(["capability","provider","input","controls"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("VideoTranslationOperationRequest: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`capability`, forKey: WireKey("capability"))
        try container.encode(`provider`, forKey: WireKey("provider"))
        try container.encode(`input`, forKey: WireKey("input"))
        try container.encode(`controls`, forKey: WireKey("controls"))
    }
}

public indirect enum CreateQuotedExecutionStatus202JSON: Codable, Sendable, Equatable {
    case `structuredRequestStatus`(StructuredRequestStatus)
    case `mediaOperation`(MediaOperation)
    public init(from decoder: any Decoder) throws {
        if let value = try? StructuredRequestStatus(from: decoder) { self = .`structuredRequestStatus`(value); return }
        if let value = try? MediaOperation(from: decoder) { self = .`mediaOperation`(value); return }
        throw SDKError.invalidResponse("CreateQuotedExecutionStatus202JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`structuredRequestStatus`(let value): try value.encode(to: encoder)
        case .`mediaOperation`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum GetProviderDiagnosticsStatus400JSON: Codable, Sendable, Equatable {
    case `proxyErrorEnvelope`(ProxyErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProxyErrorEnvelope(from: decoder) { self = .`proxyErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("GetProviderDiagnosticsStatus400JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`proxyErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public enum GetProviderDiagnosticsStatus404JSONErrorCode: String, Codable, Sendable, Equatable {
    case `providerDiagnosticsNotFound` = "provider_diagnostics_not_found"
    case `mediaOperationStoreError` = "media_operation_store_error"
    case `methodNotAllowed` = "method_not_allowed"
}

public struct GetProviderDiagnosticsStatus404JSONError: Codable, Sendable, Equatable {
    public var `code`: GetProviderDiagnosticsStatus404JSONErrorCode
    public init(`code`: GetProviderDiagnosticsStatus404JSONErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(GetProviderDiagnosticsStatus404JSONErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetProviderDiagnosticsStatus404JSONError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct GetProviderDiagnosticsStatus404JSON: Codable, Sendable, Equatable {
    public var `error`: GetProviderDiagnosticsStatus404JSONError
    public init(`error`: GetProviderDiagnosticsStatus404JSONError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(GetProviderDiagnosticsStatus404JSONError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetProviderDiagnosticsStatus404JSON: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum GetProviderDiagnosticsStatus405JSONErrorCode: String, Codable, Sendable, Equatable {
    case `providerDiagnosticsNotFound` = "provider_diagnostics_not_found"
    case `mediaOperationStoreError` = "media_operation_store_error"
    case `methodNotAllowed` = "method_not_allowed"
}

public struct GetProviderDiagnosticsStatus405JSONError: Codable, Sendable, Equatable {
    public var `code`: GetProviderDiagnosticsStatus405JSONErrorCode
    public init(`code`: GetProviderDiagnosticsStatus405JSONErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(GetProviderDiagnosticsStatus405JSONErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetProviderDiagnosticsStatus405JSONError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct GetProviderDiagnosticsStatus405JSON: Codable, Sendable, Equatable {
    public var `error`: GetProviderDiagnosticsStatus405JSONError
    public init(`error`: GetProviderDiagnosticsStatus405JSONError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(GetProviderDiagnosticsStatus405JSONError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetProviderDiagnosticsStatus405JSON: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum GetProviderDiagnosticsStatus500JSONErrorCode: String, Codable, Sendable, Equatable {
    case `providerDiagnosticsNotFound` = "provider_diagnostics_not_found"
    case `mediaOperationStoreError` = "media_operation_store_error"
    case `methodNotAllowed` = "method_not_allowed"
}

public struct GetProviderDiagnosticsStatus500JSONError: Codable, Sendable, Equatable {
    public var `code`: GetProviderDiagnosticsStatus500JSONErrorCode
    public init(`code`: GetProviderDiagnosticsStatus500JSONErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(GetProviderDiagnosticsStatus500JSONErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetProviderDiagnosticsStatus500JSONError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct GetProviderDiagnosticsStatus500JSON: Codable, Sendable, Equatable {
    public var `error`: GetProviderDiagnosticsStatus500JSONError
    public init(`error`: GetProviderDiagnosticsStatus500JSONError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(GetProviderDiagnosticsStatus500JSONError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetProviderDiagnosticsStatus500JSON: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public indirect enum GetTenantIdentityStatus400JSON: Codable, Sendable, Equatable {
    case `proxyErrorEnvelope`(ProxyErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProxyErrorEnvelope(from: decoder) { self = .`proxyErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("GetTenantIdentityStatus400JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`proxyErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public enum GetTenantProviderResourceKind: String, Codable, Sendable, Equatable {
    case `metadata` = "metadata"
    case `quotas` = "quotas"
    case `account` = "account"
}

public indirect enum GetTenantProviderResourceStatus200JSON: Codable, Sendable, Equatable {
    case `providerMetadata`(ProviderMetadata)
    case `providerQuotas`(ProviderQuotas)
    case `providerAccount`(ProviderAccount)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderMetadata(from: decoder) { self = .`providerMetadata`(value); return }
        if let value = try? ProviderQuotas(from: decoder) { self = .`providerQuotas`(value); return }
        if let value = try? ProviderAccount(from: decoder) { self = .`providerAccount`(value); return }
        throw SDKError.invalidResponse("GetTenantProviderResourceStatus200JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`providerMetadata`(let value): try value.encode(to: encoder)
        case .`providerQuotas`(let value): try value.encode(to: encoder)
        case .`providerAccount`(let value): try value.encode(to: encoder)
        }
    }
}

public enum GetTenantProviderResourceStatus404JSONErrorCode: String, Codable, Sendable, Equatable {
    case `providerResourceNotFound` = "provider_resource_not_found"
    case `providerResourceUnavailable` = "provider_resource_unavailable"
}

public struct GetTenantProviderResourceStatus404JSONError: Codable, Sendable, Equatable {
    public var `code`: GetTenantProviderResourceStatus404JSONErrorCode
    public init(`code`: GetTenantProviderResourceStatus404JSONErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(GetTenantProviderResourceStatus404JSONErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetTenantProviderResourceStatus404JSONError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct GetTenantProviderResourceStatus404JSON: Codable, Sendable, Equatable {
    public var `error`: GetTenantProviderResourceStatus404JSONError
    public init(`error`: GetTenantProviderResourceStatus404JSONError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(GetTenantProviderResourceStatus404JSONError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetTenantProviderResourceStatus404JSON: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum GetTenantProviderResourceStatus502JSONErrorCode: String, Codable, Sendable, Equatable {
    case `providerResourceNotFound` = "provider_resource_not_found"
    case `providerResourceUnavailable` = "provider_resource_unavailable"
}

public struct GetTenantProviderResourceStatus502JSONError: Codable, Sendable, Equatable {
    public var `code`: GetTenantProviderResourceStatus502JSONErrorCode
    public init(`code`: GetTenantProviderResourceStatus502JSONErrorCode) {
        self.`code` = `code`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`code` = try container.decode(GetTenantProviderResourceStatus502JSONErrorCode.self, forKey: WireKey("code"))
        let known = Set(["code"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetTenantProviderResourceStatus502JSONError: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`code`, forKey: WireKey("code"))
    }
}

public struct GetTenantProviderResourceStatus502JSON: Codable, Sendable, Equatable {
    public var `error`: GetTenantProviderResourceStatus502JSONError
    public init(`error`: GetTenantProviderResourceStatus502JSONError) {
        self.`error` = `error`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`error` = try container.decode(GetTenantProviderResourceStatus502JSONError.self, forKey: WireKey("error"))
        let known = Set(["error"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("GetTenantProviderResourceStatus502JSON: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`error`, forKey: WireKey("error"))
    }
}

public enum ListClientModelsOperation: String, Codable, Sendable, Equatable {
    case `text` = "text"
    case `dictation` = "dictation"
    case `typedDecision` = "typed_decision"
}

public enum ListTenantMediaVoicesCategory: String, Codable, Sendable, Equatable {
    case `premade` = "premade"
    case `cloned` = "cloned"
    case `generated` = "generated"
    case `professional` = "professional"
}

public enum ListTenantMediaVoicesSort: String, Codable, Sendable, Equatable {
    case `name` = "name"
    case `createdAtUnix` = "created_at_unix"
}

public enum ListTenantMediaVoicesSortDirection: String, Codable, Sendable, Equatable {
    case `asc` = "asc"
    case `desc` = "desc"
}

public enum ListTenantMediaVoicesVoiceType: String, Codable, Sendable, Equatable {
    case `personal` = "personal"
    case `community` = "community"
    case `default` = "default"
    case `account` = "account"
    case `nonDefault` = "non-default"
    case `nonCommunity` = "non-community"
    case `saved` = "saved"
}

public indirect enum PostDictationStatus400JSON: Codable, Sendable, Equatable {
    case `proxyErrorEnvelope`(ProxyErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProxyErrorEnvelope(from: decoder) { self = .`proxyErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostDictationStatus400JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`proxyErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostDictationStatus409JSON: Codable, Sendable, Equatable {
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostDictationStatus409JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostDictationStatus502JSON: Codable, Sendable, Equatable {
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostDictationStatus502JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public enum PostSystemOneContentEncoding: String, Codable, Sendable, Equatable {
    case `gzip` = "gzip"
    case `xGzip` = "x-gzip"
    case `zstd` = "zstd"
    case `identity` = "identity"
}

public enum PostSystemOneTypeSafeDangerZoneImages: String, Codable, Sendable, Equatable {
    case `true` = "true"
}

public enum PostSystemOneTypeSafeDangerZoneLongContext: String, Codable, Sendable, Equatable {
    case `true` = "true"
}

public enum PostV2MessagesFormat: String, Codable, Sendable, Equatable {
    case `textPlain` = "text/plain"
    case `applicationJson` = "application/json"
    case `applicationXml` = "application/xml"
    case `textXml` = "text/xml"
    case `textCsv` = "text/csv"
}

public enum PostV2MessagesPrefer: String, Codable, Sendable, Equatable {
    case `respondAsync` = "respond-async"
}

public enum PostV2MessagesXLLMProxyExecutionMode: String, Codable, Sendable, Equatable {
    case `background` = "background"
    case `foreground` = "foreground"
}

public indirect enum PostV2MessagesStatus200JSON: Codable, Sendable, Equatable {
    case `nativeToolResult`(NativeToolResult)
    case `variant2`(JSONValue)
    public init(from decoder: any Decoder) throws {
        if let value = try? NativeToolResult(from: decoder) { self = .`nativeToolResult`(value); return }
        if let value = try? JSONValue(from: decoder) { self = .`variant2`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus200JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`nativeToolResult`(let value): try value.encode(to: encoder)
        case .`variant2`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus400JSON: Codable, Sendable, Equatable {
    case `proxyErrorEnvelope`(ProxyErrorEnvelope)
    case `assetErrorEnvelope`(AssetErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProxyErrorEnvelope(from: decoder) { self = .`proxyErrorEnvelope`(value); return }
        if let value = try? AssetErrorEnvelope(from: decoder) { self = .`assetErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus400JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`proxyErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`assetErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus409JSON: Codable, Sendable, Equatable {
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus409JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus410JSON: Codable, Sendable, Equatable {
    case `assetErrorEnvelope`(AssetErrorEnvelope)
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? AssetErrorEnvelope(from: decoder) { self = .`assetErrorEnvelope`(value); return }
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus410JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`assetErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus413JSON: Codable, Sendable, Equatable {
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus413JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus429JSON: Codable, Sendable, Equatable {
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus429JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus500JSON: Codable, Sendable, Equatable {
    case `assetErrorEnvelope`(AssetErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? AssetErrorEnvelope(from: decoder) { self = .`assetErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus500JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`assetErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus502JSON: Codable, Sendable, Equatable {
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus502JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus503JSON: Codable, Sendable, Equatable {
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    case `proxyErrorEnvelope`(ProxyErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        if let value = try? ProxyErrorEnvelope(from: decoder) { self = .`proxyErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus503JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`proxyErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public indirect enum PostV2MessagesStatus504JSON: Codable, Sendable, Equatable {
    case `proxyErrorEnvelope`(ProxyErrorEnvelope)
    case `providerErrorEnvelope`(ProviderErrorEnvelope)
    case `structuredRequestErrorEnvelope`(StructuredRequestErrorEnvelope)
    public init(from decoder: any Decoder) throws {
        if let value = try? ProxyErrorEnvelope(from: decoder) { self = .`proxyErrorEnvelope`(value); return }
        if let value = try? ProviderErrorEnvelope(from: decoder) { self = .`providerErrorEnvelope`(value); return }
        if let value = try? StructuredRequestErrorEnvelope(from: decoder) { self = .`structuredRequestErrorEnvelope`(value); return }
        throw SDKError.invalidResponse("PostV2MessagesStatus504JSON: no schema variant matches")
    }
    public func encode(to encoder: any Encoder) throws {
        switch self {
        case .`proxyErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`providerErrorEnvelope`(let value): try value.encode(to: encoder)
        case .`structuredRequestErrorEnvelope`(let value): try value.encode(to: encoder)
        }
    }
}

public enum ReleaseFinancialQuoteJSONBodyState: String, Codable, Sendable, Equatable {
    case `released` = "released"
}

public struct ReleaseFinancialQuoteJSONBody: Codable, Sendable, Equatable {
    public var `revision`: Int64
    public var `state`: ReleaseFinancialQuoteJSONBodyState
    public init(`revision`: Int64, `state`: ReleaseFinancialQuoteJSONBodyState) {
        self.`revision` = `revision`
        self.`state` = `state`
    }
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: WireKey.self)
        self.`revision` = try container.decode(Int64.self, forKey: WireKey("revision"))
        self.`state` = try container.decode(ReleaseFinancialQuoteJSONBodyState.self, forKey: WireKey("state"))
        let known = Set(["revision","state"])
        guard container.allKeys.allSatisfy({ known.contains($0.stringValue) }) else { throw SDKError.invalidResponse("ReleaseFinancialQuoteJSONBody: undeclared property") }
    }
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: WireKey.self)
        try container.encode(`revision`, forKey: WireKey("revision"))
        try container.encode(`state`, forKey: WireKey("state"))
    }
}
