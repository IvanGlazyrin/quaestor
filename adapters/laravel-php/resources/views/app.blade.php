{{--
    Quaestor Inertia root view.

    Served UI assets come from the package asset route
    (GET {quaestor.assets_url}/{path}), so no Vite build is required.
    To customize, publish this view (vendor:publish --tag=quaestor-views) and
    edit resources/views/vendor/quaestor/app.blade.php, or point
    quaestor.root_view at your own view (for example one that uses @vite in
    development).
--}}
<!DOCTYPE html>
<html lang="{{ str_replace('_', '-', config('app.locale', 'en')) }}">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>{{ config('app.name', 'Quaestor') }}</title>
    @inertiaHead
    <link rel="stylesheet" href="{{ \Quaestor\LaravelPhp\QuaestorServiceProvider::assetUrl('style.css') }}">
</head>
<body>
    @inertia
    <script type="module" src="{{ \Quaestor\LaravelPhp\QuaestorServiceProvider::assetUrl('quaestor-ui.js') }}"></script>
</body>
</html>
