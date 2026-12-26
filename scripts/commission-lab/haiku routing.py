# The lab's only routing rubric: every piece is built and reviewed by Haiku at low effort.
import json
import sys

pieces = json.load(sys.stdin)["pieces"]
pick = {"builder": "haiku", "effort": "low", "reviewer": "haiku", "reviewer_effort": "low"}
print(json.dumps({p["id"]: pick for p in pieces}))
