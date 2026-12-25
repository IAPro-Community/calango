import 'dart:convert';

import 'package:calango_sdk/calango_sdk.dart';
import 'package:test/test.dart';

Map<String, Object?> v1Wire() => <String, Object?>{
  'manifest': <String, Object?>{
    'schema_version': 1,
    'owner_id': 'owner-fixture',
    'generated_at': '2026-12-20T00:00:00.000Z',
    'unreviewed_free_text': false,
    'consistency': 'per_collection',
    'counts': <String, Object?>{
      'agents': 0,
      'memories': 0,
      'conversations': 0,
      'messages': 0,
      'provider_accounts': 0,
      'routines': 0,
      'tasks': 0,
      'devices': 0,
      'vault_items': 0,
    },
  },
  for (final name in const [
    'agents',
    'memories',
    'conversations',
    'provider_accounts',
    'routines',
    'tasks',
    'devices',
    'vault_items',
  ])
    name: <Object?>[],
};

ExportPrivacyResponse decode(Map<String, Object?> wire) =>
    ExportPrivacyResponse.fromJson(
      jsonDecode(jsonEncode(wire)) as Map<String, Object?>,
    );

void main() {
  test('older v1 export preserves absent collections and counts', () {
    final wire = v1Wire();
    final result = decode(wire);

    expect(result.skills, isNull);
    expect(result.projects, isNull);
    expect(result.worktrees, isNull);
    expect(result.manifest.counts.skills, isNull);
    expect(result.manifest.counts.projects, isNull);
    expect(result.manifest.counts.worktrees, isNull);
    expect(result.toJson(), wire);
  });

  test('current v1 export preserves zero and nonempty collections', () {
    final wire = v1Wire();
    final manifest = wire['manifest'] as Map<String, Object?>;
    manifest['unreviewed_free_text'] = true;
    final counts = manifest['counts'] as Map<String, Object?>;
    counts.addAll(<String, Object?>{
      'skills': 1,
      'projects': 1,
      'worktrees': 0,
    });
    wire.addAll(<String, Object?>{
      'skills': <Object?>[
        <String, Object?>{'id': 'skill-fixture', 'body_md': 'Synthetic'},
      ],
      'projects': <Object?>[
        <String, Object?>{'id': 'project-fixture', 'repo_path': '/fixture'},
      ],
      'worktrees': <Object?>[],
    });

    final result = decode(wire);
    expect(result.skills?.single['body_md'], 'Synthetic');
    expect(result.projects?.single['repo_path'], '/fixture');
    expect(result.worktrees, isEmpty);
    expect(result.manifest.counts.skills, 1);
    expect(result.manifest.counts.projects, 1);
    expect(result.manifest.counts.worktrees, 0);
    expect(result.toJson(), wire);
  });
}
