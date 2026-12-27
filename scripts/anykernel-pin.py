#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-only
import runpy
from pathlib import Path
print(runpy.run_path(str(Path(__file__).with_name("package-anykernel.py")))["UPSTREAM_COMMIT"])
