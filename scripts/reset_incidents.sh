#!/bin/bash
# Reset incidents to Pending state for re-analysis
kubectl get incidents -A -o json | python3 << 'PYTHON'
import sys, json, subprocess

data = json.load(sys.stdin)
items = data.get('items', [])

for item in items:
    name = item['metadata']['name']
    namespace = item['metadata']['namespace']
    state = item.get('status', {}).get('summary', {}).get('state')
    
    if state == 'Analyzed':
        # Patch the state to Pending
        patch = json.dumps({
            'status': {
                'summary': {
                    'state': 'Pending'
                }
            }
        })
        cmd = ['kubectl', 'patch', 'incident', name, '-n', namespace, '--type', 'merge', '--patch', patch]
        subprocess.run(cmd, check=False)
        print(f"Reset {namespace}/{name} to Pending")

print(f"\nTotal incidents reset: {len([i for i in items if i.get('status', {}).get('summary', {}).get('state') == 'Analyzed'])}")
PYTHON
