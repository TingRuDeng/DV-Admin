from __future__ import annotations

import ast
import re
from pathlib import Path


def resolve_dotted_source(root: Path, dotted_path: str) -> tuple[Path, tuple[str, ...]]:
    """把 dotted path 映射到源码文件和文件内符号链。"""
    parts = dotted_path.split(".")
    for index in range(len(parts) - 1, 0, -1):
        module_name = ".".join(parts[:index])
        source_path = module_path(root, module_name)
        if source_path.exists():
            return source_path, tuple(parts[index:])
    return module_path(root, ".".join(parts[:-1])), (parts[-1],)


def module_path(root: Path, module_name: str) -> Path:
    """将模块名转换为仓库内源码路径。"""
    if module_name.startswith("drf_admin."):
        return root / "backend" / Path(*module_name.split(".")).with_suffix(".py")
    if module_name.startswith("app."):
        return root / "fastapi" / Path(*module_name.split(".")).with_suffix(".py")
    return root / Path(*module_name.split(".")).with_suffix(".py")


def source_has_symbol(source_text: str, symbol_chain: tuple[str, ...]) -> bool:
    """校验源码中存在字段契约声明的类或函数符号。"""
    if not symbol_chain:
        return False
    tree = ast.parse(source_text)
    node = find_named_node(tree.body, symbol_chain[0])
    for symbol in symbol_chain[1:]:
        if not isinstance(node, ast.ClassDef):
            return False
        node = find_named_node(node.body, symbol)
    return node is not None


def extract_dict_output_keys(root: Path, dotted_path: str) -> set[str]:
    """从函数或方法内构造的响应 dict 中提取字符串字段名。"""
    source_path, symbol_chain = resolve_dotted_source(root, dotted_path)
    tree = ast.parse(source_path.read_text(encoding="utf-8"))
    node = resolve_ast_node(tree, symbol_chain)
    if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
        return set()
    keys: set[str] = set()
    for child in ast.walk(node):
        keys.update(assigned_dict_literal_keys(child))
        keys.update(returned_dict_literal_keys(child))
        keys.update(dict_subscript_assignment_keys(child))
    return keys


def resolve_ast_node(tree: ast.AST, symbol_chain: tuple[str, ...]) -> ast.AST | None:
    """按符号链定位 AST 节点。"""
    body = getattr(tree, "body", [])
    node = find_named_node(body, symbol_chain[0]) if symbol_chain else None
    for symbol in symbol_chain[1:]:
        body = getattr(node, "body", [])
        node = find_named_node(body, symbol)
    return node


def find_named_node(nodes: list[ast.stmt], name: str) -> ast.AST | None:
    """在同一层级查找指定名称的类或函数。"""
    for node in nodes:
        if isinstance(node, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and node.name == name:
            return node
    return None


def assigned_dict_literal_keys(node: ast.AST) -> set[str]:
    """提取直接赋值给变量的 dict 字面量 key。"""
    if isinstance(node, ast.Assign) and isinstance(node.value, ast.Dict):
        return dict_literal_keys(node.value)
    if isinstance(node, ast.AnnAssign) and isinstance(node.value, ast.Dict):
        return dict_literal_keys(node.value)
    return set()


def returned_dict_literal_keys(node: ast.AST) -> set[str]:
    """提取直接 return 的 dict 字面量 key。"""
    if not isinstance(node, ast.Return) or not isinstance(node.value, ast.Dict):
        return set()
    return dict_literal_keys(node.value)


def dict_literal_keys(node: ast.Dict) -> set[str]:
    """提取单个 dict 字面量当前层级的字符串 key。"""
    return {key.value for key in node.keys if isinstance(key, ast.Constant) and isinstance(key.value, str)}


def dict_subscript_assignment_keys(node: ast.AST) -> set[str]:
    """提取 `dict_obj["field"] = value` 形式的字符串 key。"""
    if not isinstance(node, ast.Assign):
        return set()
    keys: set[str] = set()
    for target in node.targets:
        if not isinstance(target, ast.Subscript):
            continue
        if isinstance(target.slice, ast.Constant) and isinstance(target.slice.value, str):
            keys.add(target.slice.value)
    return keys


def resolve_go_source(root: Path, source: str) -> tuple[Path, str]:
    """解析 `go-backend/.../file.go:Symbol` 形式的 Go 源码证据。"""
    path_part, separator, symbol = source.partition(":")
    if not separator or not path_part or not symbol:
        raise ValueError(f"Go 字段来源必须使用 <path>:<Symbol> 格式: {source}")
    return root / path_part, symbol


def go_source_has_symbol(source_text: str, symbol: str) -> bool:
    """判断 Go 源文件声明了指定 struct 或函数符号。"""
    escaped = re.escape(symbol)
    struct_pattern = rf"(?m)^type\s+{escaped}\s+struct\s*\{{"
    func_pattern = rf"(?m)^func\s+(?:\([^)]*\)\s*)?{escaped}\s*\("
    return bool(re.search(struct_pattern, source_text) or re.search(func_pattern, source_text))


def extract_go_struct_json_fields(source_text: str, symbol: str) -> dict[str, str] | None:
    """提取 Go struct 的 JSON 字段到 Go 类型映射，展开同文件内嵌 struct。"""
    structs: dict[str, tuple[dict[str, str], list[str]]] = {}
    for match in re.finditer(r"(?ms)^type\s+(\w+)\s+struct\s*\{(.*?)^\}", source_text):
        struct_name, body = match.group(1), match.group(2)
        fields: dict[str, str] = {}
        embedded: list[str] = []
        for raw_line in body.splitlines():
            line = raw_line.strip()
            if not line or line.startswith("//"):
                continue
            field_match = re.match(r"^(\w+)\s+([^\s`]+)(?:\s+`([^`]*)`)?$", line)
            if field_match:
                _, field_type, tags = field_match.groups()
                json_tag_match = re.search(r'json:"([^"]+)"', tags or "")
                if json_tag_match:
                    json_name = json_tag_match.group(1).split(",", 1)[0]
                    if json_name and json_name != "-":
                        fields[json_name] = field_type
                continue
            if re.fullmatch(r"\w+", line):
                embedded.append(line)
        structs[struct_name] = (fields, embedded)
    if symbol not in structs:
        return None
    resolved: dict[str, str] = {}
    visiting: set[str] = set()

    def resolve(name: str) -> None:
        if name in visiting or name not in structs:
            return
        visiting.add(name)
        fields, embedded = structs[name]
        for embed_name in embedded:
            resolve(embed_name)
        for field_name, field_type in fields.items():
            resolved[field_name] = field_type

    resolve(symbol)
    return resolved
