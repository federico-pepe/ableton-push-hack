#!/usr/bin/env python3
"""Convert TONE3000 .t3kpreset or A2 .nam files into T3K VST3 presets."""

import argparse
import json
import re
import struct
import uuid
from dataclasses import dataclass
from pathlib import Path
from urllib.parse import quote


T3K_CLASS_ID = "ABCDEF019182FAEB5446544654334B30"
STATE_MAGIC = b"T3KB"
JUCE_END_MARK = bytes(16) + b"JUCEPrivateData"
PARAMETER_IDS = {
    "inputLevel", "outputLevel", "outputBalance", "toneBass", "toneMid",
    "toneTreble", "gateThreshold", "gateEnabled", "gateRelease", "gateHold",
    "gateRange", "toneEqEnabled", "pitchEnabled", "pitchSemitones",
    "pitchStep", "pitchTonality", "pitchWindow", "pitchMix", "spreadEnabled",
    "spreadOffset", "spreadWobble", "spreadWobbleEnabled", "spreadCrossover",
    "spreadCrossoverEnabled", "spreadDiffuseEnabled", "alignEnabled",
    "alignOffset", "alignWobble", "alignWobbleEnabled", "alignCrossover",
    "alignCrossoverEnabled", "alignDiffuseEnabled", "chainPanLeft",
    "chainPanRight", "chainPanLinked", "chainInvertLeft", "chainInvertRight",
}
DEFAULT_PRESET_PARAMS = {
    "inputLevel": 0.5,
    "outputLevel": 0.5,
    "outputBalance": 0.5,
    "toneBass": 5.0,
    "toneMid": 5.0,
    "toneTreble": 5.0,
    "gateThreshold": -80.0,
    "gateEnabled": 1.0,
    "gateRelease": 50.0,
    "gateHold": 20.0,
    "gateRange": 80.0,
    "toneEqEnabled": 1.0,
    "pitchEnabled": 0.0,
    "pitchSemitones": 0.0,
    "pitchStep": 1.0,
    "pitchTonality": 20000.0,
    "pitchWindow": 1.0,
    "pitchMix": 1.0,
    "spreadEnabled": 0.0,
    "spreadOffset": 0.8125,
    "spreadWobble": 0.25,
    "spreadWobbleEnabled": 1.0,
    "spreadCrossover": 0.5,
    "spreadCrossoverEnabled": 1.0,
    "spreadDiffuseEnabled": 1.0,
    "alignEnabled": 0.0,
    "alignOffset": 0.5,
    "alignWobble": 0.25,
    "alignWobbleEnabled": 0.0,
    "alignCrossover": 0.5,
    "alignCrossoverEnabled": 0.0,
    "alignDiffuseEnabled": 0.0,
    "chainPanLeft": 0.0,
    "chainPanRight": 1.0,
    "chainPanLinked": 1.0,
    "chainInvertLeft": 0.0,
    "chainInvertRight": 0.0,
}


@dataclass
class Value:
    kind: str
    data: object = None


@dataclass
class Node:
    kind: str
    props: list
    children: list

    def prop(self, key, default=None):
        return next((v for k, v in self.props if k == key), default)

    def set_prop(self, key, value):
        for i, (name, _) in enumerate(self.props):
            if name == key:
                self.props[i] = (key, value)
                return
        self.props.append((key, value))


class Reader:
    def __init__(self, data):
        self.data = memoryview(data)
        self.pos = 0

    def take(self, size):
        if size < 0 or self.pos + size > len(self.data):
            raise ValueError("truncated ValueTree data")
        start = self.pos
        self.pos += size
        return bytes(self.data[start:self.pos])

    def compressed_int(self):
        first = self.take(1)[0]
        width = first & 0x7F
        if width > 4:
            raise ValueError("invalid compressed integer")
        magnitude = int.from_bytes(self.take(width), "little") if width else 0
        return -magnitude if first & 0x80 else magnitude

    def string(self):
        end = self.data[self.pos:].tobytes().find(b"\0")
        if end < 0:
            raise ValueError("unterminated ValueTree string")
        value = self.take(end)
        self.take(1)
        return value.decode("utf-8")

    def value(self):
        size = self.compressed_int()
        if size == 0:
            return Value("void")
        if size < 0:
            raise ValueError("negative variant size")
        marker = self.take(1)[0]
        if marker == 1:
            return Value("int", struct.unpack("<i", self.take(4))[0])
        if marker == 2:
            return Value("bool", True)
        if marker == 3:
            return Value("bool", False)
        if marker == 4:
            return Value("double", struct.unpack("<d", self.take(8))[0])
        if marker == 5:
            raw = self.take(size - 1)
            if not raw.endswith(b"\0"):
                raise ValueError("unterminated variant string")
            return Value("string", raw[:-1].decode("utf-8"))
        if marker == 6:
            return Value("int64", struct.unpack("<q", self.take(8))[0])
        if marker == 7:
            nested = Reader(self.take(size - 1))
            values = [nested.value() for _ in range(nested.compressed_int())]
            if nested.pos != len(nested.data):
                raise ValueError("trailing bytes in variant array")
            return Value("array", values)
        if marker == 8:
            return Value("binary", self.take(size - 1))
        raise ValueError(f"unsupported JUCE variant marker {marker}")

    def node(self, depth=0):
        if depth > 256:
            raise ValueError("ValueTree nesting is too deep")
        kind = self.string()
        props = []
        for _ in range(self.compressed_int()):
            key = self.string()
            props.append((key, self.value()))
        children = [self.node(depth + 1) for _ in range(self.compressed_int())]
        return Node(kind, props, children)


def compressed_int(value):
    if value == 0:
        return b"\0"
    magnitude = abs(value)
    payload = magnitude.to_bytes(max(1, (magnitude.bit_length() + 7) // 8), "little")
    if len(payload) > 4:
        raise ValueError("integer is outside JUCE's compressed range")
    prefix = len(payload) | (0x80 if value < 0 else 0)
    return bytes((prefix,)) + payload


def write_string(value):
    return value.encode("utf-8") + b"\0"


def write_value(value):
    if value.kind == "void":
        return compressed_int(0)
    if value.kind == "int":
        return compressed_int(5) + b"\x01" + struct.pack("<i", value.data)
    if value.kind == "bool":
        return compressed_int(1) + (b"\x02" if value.data else b"\x03")
    if value.kind == "double":
        return compressed_int(9) + b"\x04" + struct.pack("<d", value.data)
    if value.kind == "string":
        payload = write_string(value.data)
        return compressed_int(len(payload) + 1) + b"\x05" + payload
    if value.kind == "int64":
        return compressed_int(9) + b"\x06" + struct.pack("<q", value.data)
    if value.kind == "binary":
        return compressed_int(len(value.data) + 1) + b"\x08" + value.data
    if value.kind == "array":
        payload = compressed_int(len(value.data))
        payload += b"".join(write_value(item) for item in value.data)
        return compressed_int(len(payload) + 1) + b"\x07" + payload
    raise ValueError(f"unsupported ValueTree value type {value.kind}")


def write_node(node):
    result = bytearray(write_string(node.kind))
    result += compressed_int(len(node.props))
    for key, value in node.props:
        result += write_string(key)
        result += write_value(value)
    result += compressed_int(len(node.children))
    for child in node.children:
        result += write_node(child)
    return bytes(result)


def read_preset(data):
    reader = Reader(data)
    magic = reader.take(4)
    if magic == b"T3KH":
        header_size = struct.unpack("<i", reader.take(4))[0]
        header_reader = Reader(reader.take(header_size))
        header = header_reader.node()
        if header_reader.pos != len(header_reader.data) or header.kind != "T3KPresetHeader":
            raise ValueError("invalid T3K preset header")
    elif magic != b"T3KB":
        raise ValueError("not a TONE3000 .t3kpreset file")

    preset = reader.node()
    if preset.kind != "T3KPreset" or reader.pos != len(reader.data):
        raise ValueError("invalid T3K preset body")
    snapshot = next((child for child in preset.children if child.kind == "ChainSnapshot"), None)
    params = next((child for child in preset.children if child.kind == "Params"), None)
    if snapshot is None or params is None:
        raise ValueError("preset is missing its chain or parameters")
    return preset, snapshot, params


def state_for(preset, snapshot, params):
    name = preset.prop("name", Value("string", "TONE3000 Preset")).data
    preset_id = preset.prop("id", Value("string", "")).data
    apvts = Node("PARAMETERS", [], [])
    for item in params.children:
        param_id = item.prop("id")
        value = item.prop("value")
        if param_id is not None and value is not None and param_id.data in PARAMETER_IDS:
            apvts.children.append(Node("PARAM", [("id", param_id), ("value", value)], []))
    state = Node(
        "TONE3000State",
        [
            ("schemaVersion", Value("int", 1)),
            ("inputMode", Value("string", "stereo")),
            ("editorScale", Value("double", 1.0)),
            ("editorStretch", Value("int", 0)),
            ("editorExtraHeight", Value("int", 36)),
            ("activePresetId", Value("string", preset_id)),
            ("activePresetName", Value("string", name)),
        ],
        [apvts, snapshot],
    )
    return state, name


def nam_preset(source):
    data = source.read_bytes()
    if not data or len(data) > 50 * 1024 * 1024:
        raise ValueError("NAM file must be between 1 byte and 50 MiB")
    try:
        model = json.loads(data)
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise ValueError("source is not a valid JSON NAM file") from exc

    kernel_sizes = [6] * 14 + [15, 15] + [6] * 7
    dilations = [1, 3, 7, 17, 41, 101, 239, 1, 3, 7, 17, 41, 101, 239,
                 1, 13, 1, 3, 7, 17, 41, 101, 239]

    def is_a2_shape(config):
        layers = config.get("layers")
        if not isinstance(layers, list) or len(layers) != 1:
            return False
        if config.get("head") is not None or config.get("condition_dsp") is not None:
            return False
        if not isinstance(config.get("head_scale"), (int, float)):
            return False
        if config.get("in_channels", 1) != 1:
            return False

        layer = layers[0]
        if not isinstance(layer, dict):
            return False
        channels = layer.get("channels")
        if (
            layer.get("input_size") != 1
            or layer.get("condition_size") != 1
            or channels not in (3, 8)
            or layer.get("bottleneck") != channels
        ):
            return False
        if layer.get("kernel_sizes") != kernel_sizes or layer.get("dilations") != dilations:
            return False

        activations = layer.get("activation")
        if not isinstance(activations, list) or len(activations) != 23:
            return False
        for activation in activations:
            if not isinstance(activation, dict) or activation.get("type") != "LeakyReLU":
                return False
            slope = activation.get("negative_slope", 0.0)
            if not isinstance(slope, (int, float)) or abs(slope - 0.01) > 1e-7:
                return False

        gating = layer.get("gating_mode")
        if gating is not None and (
            not isinstance(gating, list)
            or len(gating) != 23
            or any(item != "none" for item in gating)
        ):
            return False
        if layer.get("gated") is True:
            return False
        secondary = layer.get("secondary_activation")
        if secondary is not None and (
            not isinstance(secondary, list)
            or len(secondary) != 23
            or any(item is not None for item in secondary)
        ):
            return False

        head1x1 = layer.get("head1x1")
        if isinstance(head1x1, dict) and head1x1.get("active", False):
            return False
        layer1x1 = layer.get("layer1x1")
        if (
            not isinstance(layer1x1, dict)
            or not layer1x1.get("active", False)
            or layer1x1.get("groups", 1) != 1
        ):
            return False
        head = layer.get("head")
        if (
            not isinstance(head, dict)
            or head.get("out_channels") != 1
            or head.get("kernel_size") != 16
            or head.get("head_dilation", 1) != 1
            or not head.get("bias", False)
        ):
            return False

        film_keys = (
            "conv_pre_film", "conv_post_film", "input_mixin_pre_film",
            "input_mixin_post_film", "activation_pre_film", "activation_post_film",
            "layer1x1_post_film", "head1x1_post_film",
        )
        for key in film_keys:
            film = layer.get(key)
            if film is None or film is False:
                continue
            if isinstance(film, dict) and not film.get("active", False):
                continue
            return False
        return layer.get("groups_input", 1) == 1 and layer.get("groups_input_mixin", 1) == 1 and layer.get("slimmable") is None

    def is_a2_family(entry):
        if not isinstance(entry, dict):
            return False
        architecture = entry.get("architecture")
        config = entry.get("config")
        if architecture == "WaveNet":
            return isinstance(config, dict) and is_a2_shape(config)
        if architecture == "SlimmableContainer" and isinstance(config, dict):
            submodels = config.get("submodels")
            return (
                isinstance(submodels, list)
                and bool(submodels)
                and all(
                    isinstance(item, dict) and is_a2_family(item.get("model"))
                    for item in submodels
                )
            )
        return False

    if not is_a2_family(model):
        raise ValueError("NAM file does not match T3K's supported A2 model shape")

    file_hash = 1469598103934665603
    for byte in data:
        file_hash = ((file_hash ^ byte) * 1099511628211) & 0xFFFFFFFFFFFFFFFF
    model_id = file_hash % 0x7FFFFFFE + 1
    model_name = source.stem
    stash_name = f"{file_hash:016x}-{len(data)}.nam"
    model_url = "file:///tmp/LocalModels/" + quote(stash_name)
    tone = {
        "id": 0,
        "local": True,
        "title": model_name,
        "format": "nam",
        "models": [{
            "id": model_id,
            "name": model_name,
            "model_url": model_url,
        }],
    }

    bands = [
        ("lowshelf", 100.0, 0.0, 0.71),
        ("bell", 250.0, 0.0, 1.0),
        ("bell", 650.0, 0.0, 1.0),
        ("bell", 1600.0, 0.0, 1.0),
        ("bell", 3500.0, 0.0, 1.4),
        ("highshelf", 8000.0, 0.0, 0.71),
    ]
    eq = Node(
        "Eq",
        [("enabled", Value("bool", True)), ("pre", Value("bool", False))],
        [
            Node(
                "Band",
                [
                    ("type", Value("string", kind)),
                    ("freqHz", Value("double", freq)),
                    ("gainDb", Value("double", gain)),
                    ("q", Value("double", q)),
                ],
                [],
            )
            for kind, freq, gain, q in bands
        ],
    )
    cache = Node(
        "ModelCache",
        [],
        [Node(
            "CachedModel",
            [
                ("modelId", Value("int", model_id)),
                ("data", Value("binary", data)),
            ],
            [],
        )],
    )
    block = Node(
        "ChainBlock",
        [
            ("id", Value("string", uuid.uuid4().hex)),
            ("type", Value("string", "nam")),
            ("enabled", Value("bool", True)),
            ("normalize", Value("bool", True)),
            ("slimSize", Value("double", 0.0)),
            ("inputGain", Value("double", 0.5)),
            ("outputGain", Value("double", 0.5)),
            ("mix", Value("double", 1.0)),
            ("toneId", Value("int", 0)),
            ("toneJson", Value("string", json.dumps(tone, ensure_ascii=False, separators=(",", ":")))),
            ("activeModelId", Value("int", model_id)),
        ],
        [eq, cache],
    )
    snapshot = Node(
        "ChainSnapshot",
        [("stereoEnabled", Value("bool", False))],
        [Node("ChainBlocks", [], [block])],
    )
    params = Node(
        "Params",
        [],
        [
            Node(
                "Param",
                [("id", Value("string", key)), ("value", Value("double", value))],
                [],
            )
            for key, value in DEFAULT_PRESET_PARAMS.items()
        ],
    )
    preset = Node(
        "T3KPreset",
        [("id", Value("string", "")), ("name", Value("string", model_name))],
        [snapshot, params],
    )
    return preset, snapshot, params


def vstpreset(class_id, component):
    info = (
        "<?xml version='1.0' encoding='utf-8'?>\n<MetaInfo>"
        "<Attribute id='MediaType' value='VstPreset' type='string' flags='writeProtected'></Attribute>"
        "<Attribute id='PlugInCategory' value='Fx' type='string' flags='writeProtected'></Attribute>"
        "<Attribute id='plugtype' value='Fx' type='string' flags='writeProtected'></Attribute>"
        "<Attribute id='PlugInName' value='TONE3000' type='string' flags='writeProtected'></Attribute>"
        "<Attribute id='plugname' value='TONE3000' type='string' flags='writeProtected'></Attribute>"
        "<Attribute id='PlugInVendor' value='TONE3000' type='string' flags='writeProtected'></Attribute>"
        "</MetaInfo>"
    ).encode("utf-8")
    chunks = ((b"Comp", component), (b"Cont", b""), (b"Info", info))
    body = bytearray()
    entries = []
    for chunk_id, payload in chunks:
        entries.append((chunk_id, 48 + len(body), len(payload)))
        body += payload
    list_offset = 48 + len(body)
    result = bytearray(b"VST3" + struct.pack("<I", 1))
    result += class_id.encode("ascii") + struct.pack("<Q", list_offset) + body
    result += b"List" + struct.pack("<I", len(entries))
    for chunk_id, offset, size in entries:
        result += chunk_id + struct.pack("<QQ", offset, size)
    return bytes(result)


def main():
    parser = argparse.ArgumentParser(
        description=__doc__,
        epilog="NAM input must be A2-compatible with the TONE3000 plugin.",
    )
    parser.add_argument("source", type=Path)
    parser.add_argument("-o", "--output", type=Path)
    args = parser.parse_args()

    if args.source.suffix.lower() == ".nam":
        preset, snapshot, params = nam_preset(args.source)
    else:
        preset, snapshot, params = read_preset(args.source.read_bytes())
    state, name = state_for(preset, snapshot, params)
    component = STATE_MAGIC + write_node(state) + JUCE_END_MARK
    output = args.output or args.source.with_name(name + ".vstpreset")
    output.write_bytes(vstpreset(T3K_CLASS_ID, component))
    print(f"Wrote {output}")


if __name__ == "__main__":
    main()


