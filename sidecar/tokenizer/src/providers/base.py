# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Provider protocol shared by HuggingFace and ModelScope adapters."""

from __future__ import annotations

from typing import Protocol

from providers.resolution import ResolvedTokenizer


class TokenizerProvider(Protocol):
    """Protocol for a tokenizer backend that can encode text to token IDs."""

    @property
    def provider_name(self) -> str:
        """Return the normalized provider identifier."""

    @property
    def resolved_name(self) -> str:
        """Return the fully resolved tokenizer name used by the backend."""

    @property
    def resolved_tokenizer(self) -> ResolvedTokenizer:
        """Return the resolved tokenizer metadata and load kwargs."""

    def encode(self, text: str, add_special_tokens: bool = True) -> list[int]:
        """Encode plain text into token IDs."""