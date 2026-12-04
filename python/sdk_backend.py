"""Build the SDK bindings before collecting Python package sources."""

from setuptools import build_meta

from sdk_build import generate_bindings

Settings = dict[str, str | list[str]] | None

get_requires_for_build_wheel = build_meta.get_requires_for_build_wheel
get_requires_for_build_sdist = build_meta.get_requires_for_build_sdist
get_requires_for_build_editable = build_meta.get_requires_for_build_editable
prepare_metadata_for_build_wheel = build_meta.prepare_metadata_for_build_wheel
prepare_metadata_for_build_editable = build_meta.prepare_metadata_for_build_editable


def build_wheel(wheel_directory: str, config_settings: Settings = None, metadata_directory: str | None = None) -> str:
    """Build an installable wheel with the generated bindings."""
    generate_bindings()
    return build_meta.build_wheel(wheel_directory, config_settings, metadata_directory)


def build_sdist(sdist_directory: str, config_settings: Settings = None) -> str:
    """Build a self-contained source distribution."""
    generate_bindings()
    return build_meta.build_sdist(sdist_directory, config_settings)


def build_editable(wheel_directory: str, config_settings: Settings = None, metadata_directory: str | None = None) -> str:
    """Make generated types available to a source-checkout environment."""
    generate_bindings()
    return build_meta.build_editable(wheel_directory, config_settings, metadata_directory)
