<?php
use App\Services\PanelAccess;
if (PHP_SAPI !== 'cli-server' || getenv('ACCESS_LOCAL_TEST') !== '1') exit;
require getenv('SSP_ROOT').'/vendor/autoload.php';
$_ENV=['subscriptionAccess'=>['mode'=>'enforce','site'=>'fixture','keys'=>['gateway'=>['test'=>str_repeat('01',32)]],'peers'=>['127.0.0.1'],'issue'=>true],
'redis_scheme'=>'tcp','redis_host'=>'127.0.0.1','redis_port'=>(int)getenv('TEST_REDIS_PORT'),'redis_password'=>null,'redis_database'=>0];
$path=parse_url($_SERVER['REQUEST_URI'],PHP_URL_PATH);
try {PanelAccess::boot();} catch (Throwable $e){http_response_code(503);return;}
$a=PanelAccess::current();
if (!$a->verified()) {http_response_code(403);return;}
header('Content-Type: application/json');
$meta=['source'=>$_SERVER['REMOTE_ADDR'],'peer'=>$_SERVER['ACCESS_PEER_IP'],'origin'=>isset($_SERVER['HTTP_ORIGIN'])];
if ($path==='/root/auth/login') {
 header('Set-Cookie: uid=test; Path=/; Secure',false);
 header('Set-Cookie: atlas_device=demo.synthetic; Path=/; Secure',false);
 echo json_encode($meta+['platform'=>$_POST['atlas_device_v1']??'']);return;
}
if ($path==='/root/auth/device/refresh') {echo json_encode($meta+['form'=>array_keys($_POST)]);return;}
if ($path==='/root/getuserinfo' && ($_COOKIE['atlas_device']??'')==='demo.synthetic') {
 echo json_encode($meta+['ticket'=>$a->issue(42,['device','demo'])]);return;
}
if (strpos($path,'/root/link/')===0) {
 $t=basename($path);
 $ok=$a->redeem($t,function($uid,$bind){return $uid===42&&$bind===['device','demo'];},true);
 if (!$ok || isset($_SERVER['HTTP_COOKIE'])){http_response_code(403);return;}
 echo json_encode($meta+['query'=>$_SERVER['QUERY_STRING'],'identity'=>$a->bit()]);return;
}
http_response_code(404);
