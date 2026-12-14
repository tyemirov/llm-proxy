"""Generate the Python SDK's bindings from its bundled OpenAPI profile."""

from __future__ import annotations

import json
import keyword
import re
from pathlib import Path
from typing import Any

_PACKAGE = Path(__file__).resolve().parent / "llm_proxy_client"
_PROFILE = "_sdk_profile.json"
_JSON = "application/json"
_MULTIPART = "multipart/form-data"
_EVENT_STREAM = "text/event-stream"
_PARAMETER_GROUPS = (("path", "pathParameters"), ("query", "queryParameters"), ("headers", "requestHeaders"))
_SCALAR_TYPES = {"boolean": "bool", "integer": "int", "null": "None", "number": "float", "string": "str"}
_GENERATED = "# Generated from the OpenAPI profile by sdk_build.py."

Schema = dict[str, Any]


def _type_name(value: str) -> str:
    return "".join(part[:1].upper() + part[1:] for part in re.split(r"[^a-zA-Z0-9]+", value))


def _operation_name(value: str) -> str:
    return re.sub(r"([a-z0-9])([A-Z])", r"\1_\2", value).upper()


def _quote(value: object) -> str:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def _reference(schema: Schema) -> str:
    return schema.get("$ref", "").rsplit("/", 1)[-1]


def _object_fields(schema: Schema, definitions: dict[str, Schema], seen: frozenset[str] = frozenset()) -> tuple[dict[str, Schema], set[str]]:
    reference = _reference(schema)
    if reference:
        if reference in seen:
            raise ValueError(f"circular allOf model {reference}")
        return _object_fields(definitions[reference], definitions, seen | {reference})
    fields: dict[str, Schema] = {}
    required: set[str] = set()
    for branch in schema.get("allOf", ()):
        branch_fields, branch_required = _object_fields(branch, definitions, seen)
        fields.update(branch_fields)
        required.update(branch_required)
    fields.update(schema.get("properties", {}))
    required.update(schema.get("required", ()))
    return fields, required


def render_models(profile: dict[str, Any]) -> str:
    """Render operation-specific type declarations from the projected contract."""
    definitions = profile["schemas"]
    records: dict[str, tuple[dict[str, Schema], set[str]]] = {}
    record_order: list[str] = []
    aliases: dict[str, str] = {}

    def render_type(schema: Schema, name: str) -> str:
        reference = _reference(schema)
        if reference:
            return reference
        if "const" in schema:
            value = schema["const"]
            literal = str(value) if isinstance(value, bool) else _quote(value)
            return "None" if value is None else f"Literal[{literal}]"
        if "enum" in schema:
            literals = [str(value) if value is None or isinstance(value, bool) else _quote(value) for value in schema["enum"]]
            return f"Literal[{', '.join(literals)}]"
        if "oneOf" in schema or "anyOf" in schema:
            variants = schema["oneOf"] if "oneOf" in schema else schema["anyOf"]
            return " | ".join(dict.fromkeys(render_type(item, f"{name}Variant{index}") for index, item in enumerate(variants, 1)))
        kind = schema.get("type")
        if isinstance(kind, list):
            return " | ".join(render_type({**schema, "type": branch}, name) for branch in kind)
        fields, required = _object_fields(schema, definitions)
        if fields:
            if name not in records:
                record_order.append(name)
            records[name] = fields, required
            return name
        if kind == "array":
            return f"list[{render_type(schema.get('items', {}), name + 'Item')}]"
        extra = schema.get("additionalProperties")
        if kind == "object" and isinstance(extra, dict):
            return f"dict[str, {render_type(extra, name + 'Value')}]"
        return _SCALAR_TYPES.get(kind, "JSONValue")

    for name, schema in definitions.items():
        annotation = render_type(schema, name)
        if annotation != name:
            aliases[name] = annotation

    inputs: list[str] = []
    methods: list[str] = []
    for identifier, binding in profile["operations"].items():
        name = _type_name(identifier)
        inputs.append(f"class {name}Input(TypedDict):")
        for group, key in _PARAMETER_GROUPS:
            parameters = binding[key]
            if parameters:
                shape = {"properties": {parameter["name"]: parameter["schema"] for parameter in parameters},
                         "required": [parameter["name"] for parameter in parameters if parameter["required"]]}
                annotation = render_type(shape, name + _type_name(group))
                inputs.append(f"    {group}: {annotation if shape['required'] else f'NotRequired[{annotation}]'}")
        request = binding["request"]
        if request is not None:
            bodies = [
                f"JSONBody[{_reference(schema)}]" if media == _JSON and _reference(schema)
                else "MultipartBody" if media == _MULTIPART else "BinaryBody"
                for media, schema in request["content"].items()
            ]
            if identifier == "postSystemOne":
                bodies.append("BinaryBody")
            annotation = " | ".join(dict.fromkeys(bodies))
            inputs.extend([f"    body: {annotation if request['required'] else f'NotRequired[{annotation}]'}",
                           "    content_type: NotRequired[str]"])
        inputs.extend(["    timeout_seconds: NotRequired[float]", "", ""])
        results = [
            (media, schema)
            for status, response in binding["responses"].items()
            if re.fullmatch(r"2\d\d", status)
            for media, schema in (response["content"] or {"": {}}).items()
        ]
        variants: list[str] = []
        for index, (media, schema) in enumerate(results, 1):
            if schema.get("format") == "binary" or schema.get("contentEncoding") == "binary":
                variants.append("bytes")
            elif media == _JSON:
                variants.append(render_type(schema, f"{name}ResultVariant{index}"))
            elif media == _EVENT_STREAM:
                variants.append("BufferedEventStream")
            elif not media:
                variants.append("None")
            else:
                variants.append("str" if media.startswith("text/") or media == "application/xml" else "bytes")
        aliases[f"{name}Result"] = " | ".join(dict.fromkeys(variants))
        operation = _operation_name(identifier)
        methods.append(f"    {operation}: TypedOperation[{name}Input, {name}Result] = TypedOperation(Operation.{operation})")

    bodies = []
    # Rendering nested fields can append another named record to this list.
    for name in record_order:
        fields, required = records[name]
        annotations = {}
        for field, schema in fields.items():
            annotation = render_type(schema, name + _type_name(field))
            annotations[field] = annotation if field in required else f"NotRequired[{annotation}]"
        if all(re.fullmatch(r"[A-Za-z_]\w*", field) and not keyword.iskeyword(field) for field in annotations):
            bodies.extend([f"class {name}(TypedDict):", *(f"    {field}: {annotation}" for field, annotation in annotations.items()), "", ""])
        else:
            bodies.extend([f"{name} = TypedDict({_quote(name)}, {{",
                           *(f"    {_quote(field)}: {_quote(annotation)}," for field, annotation in annotations.items()), "})", "", ""])

    return "\n".join([
        _GENERATED, '"""Typed operation inputs and results derived from the application OpenAPI contract."""',
        "from __future__ import annotations", "", "from typing import Literal, NotRequired, TypeAlias, TypedDict, Union", "",
        "from ._sdk_operations import Operation", "from .client import JSONValue",
        "from .typed_sdk import BinaryBody, BufferedEventStream, JSONBody, MultipartBody, TypedOperation", "", "",
        *bodies, *(f"{name}: TypeAlias = {_quote(annotation)}" for name, annotation in aliases.items()), "", "",
        *inputs, "class TypedOperations:", '    """The operation-specific entry points for the application SDK."""', "", *methods, "",
    ])


def generate_bindings() -> None:
    """Write both generated modules into the package before collecting its sources."""
    profile = json.loads((_PACKAGE / _PROFILE).read_text(encoding="utf-8"))
    operations = [
        _GENERATED, "from enum import StrEnum", "", "", "class Operation(StrEnum):",
        '    """An application operation in the LLM Proxy HTTP contract."""', "",
        *(f"    {_operation_name(identifier)} = {_quote(identifier)}" for identifier in profile["operations"]), "",
    ]
    for filename, contents in (("_sdk_operations.py", "\n".join(operations)), ("models.py", render_models(profile))):
        target = _PACKAGE / filename
        target.write_text(contents, encoding="utf-8")


if __name__ == "__main__":
    generate_bindings()
