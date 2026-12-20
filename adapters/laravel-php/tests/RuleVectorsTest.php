<?php

require_once __DIR__ . '/../src/QueryBuilder.php';
require_once __DIR__ . '/../src/Validation.php';

use Quaestor\LaravelPhp\Validation;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

// One shared source of truth: every stack reads spec/rule-vectors.json.
$path = __DIR__ . '/../../../spec/rule-vectors.json';
$raw = file_get_contents($path);
assert($raw !== false, "cannot read $path");
$file = json_decode($raw, true);
assert(is_array($file) && isset($file['vectors']) && count($file['vectors']) > 0, 'rule vectors must be a non-empty list');

$failures = [];
foreach ($file['vectors'] as $vector) {
    $label = $vector['context']['label'] ?? 'Field';
    $form = ['fields' => ['field' => ['rules' => $vector['rules'], 'label' => $label]]];
    $data = ['field' => $vector['value']];
    $errors = Validation::validate($form, $data);
    $valid = empty($errors['field']);
    if ($valid !== $vector['valid']) {
        $failures[] = sprintf(
            '%s: rules %s on %s: expected valid=%s, got valid=%s (%s)',
            $vector['id'],
            $vector['rules'],
            json_encode($vector['value']),
            var_export($vector['valid'], true),
            var_export($valid, true),
            implode('; ', $errors['field'] ?? [])
        );
    }
}
assert($failures === [], "shared rule vectors failed:\n" . implode("\n", $failures));
echo "OK\n";
