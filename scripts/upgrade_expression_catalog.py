# -*- coding: utf-8 -*-
"""升级 assets/catalog/prompt_craft_library.json 中全部 101 条表情词典为 FACS 具象视觉词条。"""

import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CATALOG_PATH = os.path.join(ROOT, "assets", "catalog", "prompt_craft_library.json")

NEG_NO_BRIGHT_SMILE = (
    "露齿大笑，灿烂微笑，甜美笑容，弯眼月牙笑，苹果肌鼓起，亲和温柔神态，五官变形扭曲，夸张卡通表情"
)
NEG_NO_TEETH_COLD = (
    "露齿笑，张嘴笑，灿烂大笑，弯眼笑意，苹果肌隆起，温和友善表情，面部变形扭曲，卡通化"
)
NEG_BRIGHT_SMILE = (
    "面无表情，紧闭嘴唇不笑，眉头紧锁，悲伤委屈，愤怒怒视，眼神冰冷麻木，五官变形扭曲"
)
NEG_SOFT_SMILE = (
    "张大嘴夸张大笑，狰狞凶狠，紧锁眉头愤怒，流泪痛苦，面无表情呆滞，五官变形"
)
NEG_SAD_GRIEF = (
    "嘴角上扬微笑，露齿大笑，开心愉快，得意傲慢，眼神轻松欢快，五官变形扭曲"
)
NEG_ANGER_FIERCE = (
    "柔和微笑，露齿大笑，甜美可人，委屈怯懦，眼神柔和迷离，面无表情松弛，五官变形"
)
NEG_FEAR_SHOCK = (
    "平静微笑，淡定松弛，半闭困倦，得意自信，傲慢冷笑，五官变形扭曲"
)
NEG_THINK_MICRO = (
    "夸张露齿大笑，歇斯底里狂怒，五官极度扭曲，卡通夸大表情"
)
NEG_ROMANTIC_STATE = (
    "呆板僵硬木讷，狰狞怒视，惊恐扭曲，夸张滑稽表情，五官变形"
)

# 格式: id -> (prompt_zh, prompt_en, negative_prompt, f_action_units, visual_edit_zh)
UPGRADES = {
    "craft_expr_001": (
        "微笑，双唇轻合不露齿，双侧嘴角柔和等幅上扬，脸颊微抬，眼神温润舒展",
        "gentle smile, lips softly closed without showing teeth, bilateral mouth corners curved gently upward, softly raised cheeks, warm relaxed eyes",
        NEG_SOFT_SMILE,
        "AU12对称轻扬+AU6微收，闭唇不露齿，眉间完全舒展",
        "将人物唇部转为柔和闭合微扬弧度且不露牙齿，脸颊轻抬，眉心松弛，眼底带自然暖意",
    ),
    "craft_expr_002": (
        "露齿大笑，双唇大幅拉开露出上排洁白牙齿，双侧嘴角高扬，眼角收缩挤出笑纹，苹果肌隆起",
        "big grin showing upper teeth, wide upturned mouth corners, crinkled eye corners with Duchenne crow's feet, lifted plump cheeks",
        NEG_BRIGHT_SMILE,
        "AU12大幅上扬+AU6强烈抬颊+AU25分唇露齿",
        "双唇明显分开露出自然上排牙齿，嘴角大幅向两侧上方拉升，苹果肌饱满抬起，外眼角出现自然笑纹",
    ),
    "craft_expr_003": (
        "开怀大笑，头部微向后仰，嘴巴大张露出上下齿，眉梢上挑、双眼弯眯成缝，眼角泛起笑泪光",
        "laughing out loud, head tilted slightly back, mouth wide open showing teeth, raised outer brows, eyes squeezed shut in joy",
        NEG_BRIGHT_SMILE,
        "AU12+AU6+AU26张颌+AU43笑眯眼，头部微仰",
        "下颌下垂嘴巴明显张开笑出声态，脸颊高高隆起，双眼因笑意眯弯，头颈微微后仰释放动感",
    ),
    "craft_expr_004": (
        "喜极而泣，眼眶泛红蓄满晶莹泪光并有泪水滑落脸颊，同时嘴角上扬呈感动笑容，眉梢微垂",
        "tears of joy, reddened glistening eyes with tear tracks down cheeks while mouth corners curve upward in a moved smile",
        "冷漠无情，愤怒咬牙，夸张嚎啕痛哭扭曲，面无表情，五官变形",
        "AU12微笑抬颊+AU6微挤眼+泪光泪痕叠加",
        "保留眼眶湿润泛红与脸颊滚落晶莹泪珠，同时双唇向两侧上方柔和牵起呈现克制欣慰的笑弧",
    ),
    "craft_expr_005": (
        "抿嘴笑，双唇轻抿闭合不露齿，仅单侧嘴角俏皮微扬，下唇微向内收，眼神明亮带一丝促狭",
        "playful lip-pressed smirk, lips closed tightly without teeth, one mouth corner lifted playfully, bright mischievous gaze",
        "张嘴露齿大笑，愁眉苦脸，嚎啕哭泣，死寂冷漠眼神，五官变形",
        "单侧AU12微扬+AU24轻抿闭唇+AU14嘴角轻收",
        "双唇紧闭轻抿不露齿，左侧嘴角略高于右侧形成俏皮笑窝，眼神灵动聚焦带轻快调侃感",
    ),
    "craft_expr_006": (
        "傻笑，嘴巴微张轻咧，脸颊松弛微鼓，眉眼弯起带几分天真懵懂，视线略显涣散憨态",
        "goofy innocent smile, slightly parted lips grinning softly, relaxed rounded cheeks, crescent eyes with naive carefree gaze",
        NEG_SOFT_SMILE,
        "AU12放松上扬+AU25微张唇+AU6轻柔弯眼",
        "面部整体肌肉松弛柔和，嘴唇微张呈天真轻咧状，眉眼舒展弯起，透露纯真不设防神态",
    ),
    "craft_expr_007": (
        "狂喜，双眼圆睁且瞳孔明亮，双颊泛起明显红晕，嘴角高挑张开，眉弓充分抬起神采飞扬",
        "ecstatic look, wide sparkling eyes, visibly flushed cheeks, broad exuberant open smile, raised brows radiating pure thrill",
        NEG_BRIGHT_SMILE,
        "AU5+AU1/AU2抬眉+AU12+AU6+面部潮红",
        "睁大明亮双眼、眉毛高扬，面颊呈自然兴奋红晕，双唇张开嘴角高度上扬呈现极度兴奋神态",
    ),
    "craft_expr_008": (
        "温暖的笑，双唇温和闭合并嘴角微上翘，眼轮匝肌柔和收紧带细微弯弧，目光专注柔和",
        "warm gentle smile, softly closed lips upturned, gentle orbicularis contraction around eyes, tender steady gaze",
        NEG_SOFT_SMILE,
        "AU12柔扬+AU6轻柔抬颊+放松额眉",
        "保持自然柔和微笑、双唇闭合或微启，眼底流露温和专注目光，面部无紧绷棱角",
    ),
    "craft_expr_009": (
        "得意的笑，下巴微微抬高，单侧嘴角明显挑起或轻咧，上眼睑微垂呈俯视笃定神色",
        "smug triumphant smirk, chin slightly raised, one side of mouth curled up knowingly, half-hooded confident eyes",
        "卑微怯懦，哭泣哀伤，惊恐睁大眼，呆滞木然，五官变形",
        "单侧AU12上扬+AU17推下巴微仰+AU7眼睑微垂",
        "微抬下颌形成居高临下视角，嘴角向一侧挑起显露笃定得意弧度，上眼睑微遮瞳孔",
    ),
    "craft_expr_010": (
        "苦笑，内眉端微抬蹙起成轻微八字，双唇闭合勉强向两侧平牵又微微下扯，眼底透出疲惫无奈",
        "wry bittersweet smile, inner brows drawn slightly up and inward, closed lips stretched weakly with downward tension, weary eyes",
        "开怀露齿大笑，甜美阳光微笑，凶狠暴怒，面无表情僵硬，五官变形",
        "AU1内眉微抬+AU14拉紧嘴角+微弱AU12与AU15拮抗",
        "双眉内侧轻蹙显出无奈，嘴角仅极轻微外拉并压紧嘴唇不露齿，眼神疲惫而克制",
    ),
    "craft_expr_011": (
        "假笑，双唇紧闭勉强平牵嘴角不露齿，苹果肌与眼周肌肉完全静止无笑纹，眼神空洞疏离",
        "fake polite smile, closed lips forced into a shallow curve without teeth, completely static unraised cheeks and eyes, hollow gaze",
        "露齿灿烂大笑，眼角弯眯笑纹，发自内心欢快眼神，甜美娇憨，五官变形",
        "机械AU12微牵嘴角，严格无AU6抬颊与鱼尾纹",
        "仅唇线两端极其僵硬地微翘，脸颊与下眼睑肌肉保持平直静止、无任何笑纹，双眼直视无温度",
    ),
    "craft_expr_012": (
        "灿烂的笑，双唇明亮张开露出整齐上齿，苹果肌饱满隆起，双眸弯起充满阳光生机",
        "radiant beaming smile, parted lips revealing bright upper teeth, lifted glowing cheeks, joyful curved eyes",
        NEG_BRIGHT_SMILE,
        "AU12+AU6+AU25标准饱满露齿笑",
        "展露对称而饱满的露齿微笑，双颊圆润上提，双眼明亮微弯焕发阳光般活力神采",
    ),
    "craft_expr_013": (
        "嘲笑，单侧嘴角轻蔑斜勾、鼻翼微皱，一侧眉梢挑起而下眼睑微眯斜睨，满含讥讽不屑",
        "mocking sneer, one mouth corner pulled sharply sideways and up, slight nose wrinkle, one raised brow, narrowed derisive eyes",
        NEG_NO_BRIGHT_SMILE,
        "单侧AU12/AU14斜扯+AU9轻微皱鼻+AU7眯眼",
        "鼻翼与上唇单侧微皱起，一侧嘴角带讥讽意味向斜上方拉扯，双唇闭合或微露齿缝，眼神斜睨轻蔑",
    ),
    "craft_expr_014": (
        "冷笑，双唇闭合不露齿，仅单侧嘴角轻微上勾而另一侧平直，脸颊不上提，下眼睑微收紧，眼神冷峻锐利无笑意",
        "cold smirk, closed lips without showing teeth, only one corner of mouth slightly curled upward while the other side stays flat, unraised cheeks, tightened lower eyelids, icy emotionless gaze",
        NEG_NO_BRIGHT_SMILE,
        "单侧AU12微勾+AU14收紧+AU7下睑微收，严格无AU6抬颊与露齿",
        "彻底抹平开心笑意：双唇严密闭合不露任何牙齿，左或右单侧嘴角极其克制地冷峻上挑、另一侧平直，脸颊不上抬，眉峰微沉、双眼冷冽审视",
    ),
    "craft_expr_015": (
        "甜美的笑，嘴唇柔润闭合微翘或微露少许上齿，苹果肌粉嫩轻抬，眼波弯柔灵动",
        "sweet innocent smile, soft upturned lips closed or faintly showing upper teeth, gentle rosy cheeks, bright curved eyes",
        NEG_SOFT_SMILE,
        "AU12柔和+AU6轻柔抬颊+AU5微睁明亮眼眸",
        "唇线柔和上扬、面部线条圆润轻柔，双眼清澈微弯带亲和甜美感，脸颊保留自然微红弧度",
    ),
    "craft_expr_016": (
        "开心的眨眼，单侧眼睑调皮闭合、同侧脸颊微挤，另一只眼亮晶晶带笑意，嘴角轻翘",
        "happy playful wink, one eye squeezed shut while the other shines brightly, upturned playful mouth corners",
        "双眼对称呆滞，哭泣皱眉，冷漠阴沉，愤怒咬牙，五官变形",
        "单侧AU46闭合+AU12上扬+另一眼AU6明亮",
        "仅单只眼睛自然闭合挤出小弯弧，另一只眼睛清亮睁开，嘴角向两侧上翘呈现俏皮灵动神态",
    ),
    "craft_expr_017": (
        "羞涩的笑，脸颊与耳根泛起微红，头部微低、视线略向下方或斜侧躲闪，双唇轻合含蓄浅笑",
        "shy blushing smile, soft pink blush on cheeks, head slightly lowered with averted downcast gaze, modest closed-lip smile",
        "狂妄大笑，嚣张仰头俯视，凶狠怒目，僵硬面无表情，五官变形",
        "AU12含蓄微扬+面部羞红+头颈微倾下垂",
        "微低头并将视线稍向下侧方回避镜头，双唇闭合含蓄浅弯，双颊浮现自然粉红晕",
    ),
    "craft_expr_018": (
        "充满希望，双眼微微睁大透出高光、目光略微抬起望向远方，眉弓舒展，双唇闭合带淡淡微翘",
        "hopeful look, slightly widened glistening eyes gazing upward toward the distance, relaxed lifted brows, gentle subtle closed-lip curve",
        NEG_SAD_GRIEF,
        "AU5微睁亮眼+轻微AU1/2舒展抬眉+温和AU12",
        "抬眼凝视远方且瞳孔含清晰高光，双眉温和舒展不皱，唇角仅轻微上扬显露坚定期待",
    ),
    "craft_expr_019": (
        "安心，紧绷的眉心与下颌彻底放松，双唇微启仿佛轻吐一口气，眼睑柔缓下垂眼神安宁",
        "relieved expression, relaxed brow and jaw, lips slightly parted in a gentle exhale, soft calm eyes",
        "紧绷咬牙，惊恐睁大眼，焦躁皱眉，嚎啕哭泣，五官变形",
        "全身肌肉解张+AU25唇微松开+柔缓眼睑",
        "额眉与下颌线完全松弛垂落，嘴唇轻微分开呈舒缓吐气态，眼神柔和安定无焦虑紧张",
    ),
    "craft_expr_020": (
        "宠溺，双眼柔和半眯含着细腻暖光直视目标，眉眼向内轻柔聚拢，双唇带一抹温柔包容浅笑",
        "doting affectionate gaze, soft warm eyes focused tenderly, relaxed brows, gentle indulgent closed-lip smile",
        "凶狠怒视，冷漠厌恶，惊恐呆滞，夸张张嘴大笑，五官变形",
        "AU6柔抬+AU12温和闭合浅笑+柔和聚焦眼神",
        "保持极柔和专注的凝望眼神与微弯眼角，唇角轻扬不张扬，全体现包容温柔神情",
    ),
}

UPGRADES.update({
    "craft_expr_021": (
        "流泪，双眉内端上挑紧蹙、眼神哀伤湿润，晶莹泪水溢出眼眶顺脸颊滑落，嘴角自然下撇",
        "crying with tears rolling down cheeks, inner brows pulled up and inward, glistening reddened eyes, downturned mouth corners",
        NEG_SAD_GRIEF,
        "AU1内眉上提+AU4皱眉+AU15嘴角下垂+面部泪痕",
        "双眉内侧明显上挑并聚拢，下眼睑微颤蓄泪且颊面见真实细泪痕，嘴角自然微垂呈现真切哀伤",
    ),
    "craft_expr_022": (
        "无声落泪，面部克制平稳不大动，仅眼眶泛红、一行清泪静静滑下颧骨，双唇微抿强忍悲痛",
        "silent tears, composed motionless face with reddened eyes and a single clear tear trailing down cheek, subtly pressed lips",
        "嘴角上扬微笑，夸张五官扭曲嚎哭，愤怒咆哮，五官变形",
        "克制AU1微提+单道清泪轨迹+AU24轻压双唇",
        "保持五官大体静止克制、双唇微抿不下撇过甚，仅眼周微红并在颊侧保留清晰单道滚落泪水",
    ),
    "craft_expr_023": (
        "嚎啕大哭，双眉痛苦紧皱拧结，双眼紧闭挤满泪水，嘴巴大张下唇颤抖、鼻翼扩张面容抽搐",
        "sobbing uncontrollably, brows tightly knotted in anguish, eyes squeezed shut overflowing with tears, wide open crying mouth",
        NEG_SAD_GRIEF,
        "AU1+AU4强皱眉+AU6/43挤闭眼+AU26张嘴哭+AU15",
        "眉头极度紧锁挤出竖纹、双目紧闭眼角鼻梁湿红，嘴巴明显张开呈痛苦抽泣状态",
    ),
    "craft_expr_024": (
        "红眼眶，巩膜与下睑缘明显泛红充血，眼中蓄满欲坠未落的泪光，内眉微挑强忍克制",
        "teary-eyed, visibly reddened sclera and lower eyelids brimming with unshed tears, slightly raised inner brows",
        NEG_SAD_GRIEF,
        "AU1内眉微抬+下睑微紧+充血红眼眶与泪膜",
        "眼眶周围与眼白轻微充血泛红，下睑边缘亮晶晶蓄着泪水但尚未落颊，双唇微抿强忍",
    ),
    "craft_expr_025": (
        "委屈，水汪汪湿润双眼微微仰视，内眉微蹙如小八字，下巴微抬轻挤使下唇略微翘起微颤",
        "wronged pouting look, watery eyes looking slightly up, inner brows pulled up gently, lower lip pushed out and trembling",
        NEG_SAD_GRIEF,
        "AU1内眉上提+AU17下巴推下唇微嘟+湿润大眼",
        "眉心微蹙、下唇微微向外翘嘟带轻颤感，眼中泛着委屈水光略微向上凝望",
    ),
    "craft_expr_026": (
        "忧郁，眼神失焦低垂略偏下方，上眼睑沉重半遮瞳孔，眉心浅蹙，双唇闭合毫无弧度",
        "melancholic look, unfocused downcast eyes under heavy upper lids, slight inner brow tension, flat closed lips",
        NEG_SAD_GRIEF,
        "低张力AU1+AU41眼睑微垂+AU15唇角平直微垂",
        "视线微向下偏移失焦、上眼皮略显沉重，嘴唇平整闭合不扬起，整体肌肉沉静低落",
    ),
    "craft_expr_027": (
        "心碎，眼神瞬间破碎涣散，双唇微启轻微发颤，内眉高挑紧蹙、下睑泛红透出深沉绝望",
        "heartbroken expression, shattered unfocused eyes, slightly parted trembling lips, raised furrowed inner brows",
        NEG_SAD_GRIEF,
        "AU1+AU4深度紧蹙+AU25微颤分唇+破碎失神眼神",
        "内眉急剧抬蹙、眼眸失去高光泛起深重哀痛，嘴唇微张仿佛气息抽离、面颊失色",
    ),
    "craft_expr_028": (
        "绝望，眼神彻底空洞僵死直望虚空，眼周肌肉失去全部张力，嘴唇微张苍白无生气",
        "desperate hopeless expression, hollow lifeless stare into void, slack facial muscles, pale slightly parted lips",
        NEG_SAD_GRIEF,
        "低肌肉张力+呆滞空洞凝视+微垂下颌",
        "双目呆滞空洞毫无焦距，面颊与嘴角彻底失力微垂，脸色略显苍白沉寂",
    ),
    "craft_expr_029": (
        "疲惫，眼睑沉重低垂半遮双目，眼下呈明显青灰黑眼圈与眼袋，脸色偏苍白，双唇干涩闭合",
        "exhausted expression, heavy drooping eyelids, pronounced dark under-eye circles, pale complexion, slack closed lips",
        "神采奕奕，灿烂大笑，精力充沛亮眼，夸张愤怒，五官变形",
        "AU41沉重垂睑+黑眼圈眼窝阴影+整体松垮低张力",
        "上眼皮沉重下压、眼周呈现疲态暗影与倦怠眼神，嘴角平直微松，神情精疲力竭",
    ),
    "craft_expr_030": (
        "懊悔，羞愧地微微垂头并将视线斜移向一旁，内眉深蹙显出愧疚，下唇被轻微咬紧或抿紧",
        "remorseful guilty expression, head slightly bowed with eyes averted sideways in shame, furrowed inner brows, pressed lips",
        NEG_SAD_GRIEF,
        "AU1+AU4苦恼眉+视线侧下躲闪+AU24紧抿嘴唇",
        "视线明显避开镜头转向侧下方，双眉内端紧聚，双唇抿紧显露内疚自责神情",
    ),
    "craft_expr_031": (
        "沮丧，头部微微前倾低垂，肩颈微塌，双目垂视地面、眼皮半盖，嘴角明显下撇颓丧",
        "depressed crestfallen look, head slightly bowed downward, downcast half-closed eyes, clearly downturned mouth corners",
        NEG_SAD_GRIEF,
        "AU15嘴角下拉+垂目低头+低肌肉张力",
        "微低头垂眸向下看、唇角向斜下方拉垂，神情萎靡消沉",
    ),
    "craft_expr_032": (
        "失落，轻微皱眉叹息状，双唇微启仿佛正轻叹一口气，眼神黯淡略微失焦看向下方",
        "disappointed sighing look, slight frown, lips gently parted in quiet exhale, dimmed downcast gaze",
        NEG_SAD_GRIEF,
        "微弱AU4+AU15微垂+AU25叹气微张唇",
        "眉间浅浅锁紧、眼神黯然微垂，唇缝轻启呈无声叹息状，嘴角略微向下",
    ),
    "craft_expr_033": (
        "楚楚可怜，微微低头却睁大清澈湿润双眼怯生生仰视镜头，内眉微挑呈八字、双唇微抿微翘",
        "pitiful pleading look, head tilted down while large watery eyes gaze timidly upward, raised inner brows, soft closed lips",
        "高傲蔑视，凶狠咆哮，灿烂咧嘴大笑，冷酷无情，五官变形",
        "AU1八字柔眉+AU5睁大湿润仰视瞳孔+轻微低头",
        "微低颌抬眼向上怯弱凝望，双眼明亮蓄有湿意、内眉柔和上抬呈现恳求脆弱感",
    ),
    "craft_expr_034": (
        "麻木，整张脸五官完全平直静止无任何起伏，瞳孔散焦空洞呆滞，嘴唇闭合呈水平直线",
        "numb deadpan expression, completely flat motionless facial muscles, unfocused blank eyes, straight closed horizontal lips",
        "开心微笑，露齿笑，愤怒皱眉，惊恐瞪眼，夸张表情，五官变形",
        "全脸零AU激活，水平直线唇+平直眉+失焦眼神",
        "彻底清除全部情绪褶皱与笑意：双唇平直闭合、苹果肌静止、双眉平缓、双眼毫无波动直视前方",
    ),
    "craft_expr_035": (
        "强颜欢笑，眼眶微红含着压抑泪水、内眉微蹙，同时双唇牵强上扯出微颤苦涩浅笑不露齿",
        "smiling through pain, reddened misty eyes and slightly furrowed inner brows while lips force a trembling closed-lip smile",
        "无忧无虑灿烂大笑，眼角欢快弯笑，暴怒狰狞，五官变形",
        "AU1/4哀伤眉眼与牵强AU12微扬唇角冲突叠加",
        "上半张脸呈现泛红湿润哀伤眼神与微蹙内眉，下半张脸嘴角极其勉强地微微上扯带颤抖感",
    ),
    "craft_expr_036": (
        "皱眉，双眉间强烈向中央下压聚拢挤出深竖纹，额头轻微起皱，上眼睑微压、双唇闭合微抿",
        "frowning intensely, brows pulled sharply down and together creating vertical glabellar creases, closed tense lips",
        NEG_ANGER_FIERCE,
        "强AU4皱眉肌+AU24紧闭唇+平直或微垂嘴角",
        "双眉明显下压并向鼻根挤压出竖向皱纹，双唇闭合微紧呈现明显不满严厉神情",
    ),
    "craft_expr_037": (
        "怒视，双眉锐利倒压、上睑微垂而下睑高度绷紧，瞳孔如针般死死锁住目标，下颌紧咬",
        "intense angry glare, sharply lowered brows, tensed lower eyelids, piercing focused eyes locked on target, clenched jaw",
        NEG_ANGER_FIERCE,
        "AU4压眉+AU7绷紧下眼睑+锐利直视眼神+紧抿双唇",
        "眉峰压低聚拢、下眼睑收紧眯成锐利审视状，眼神极具压迫感直盯镜头，嘴唇紧闭下颌紧绷",
    ),
    "craft_expr_038": (
        "暴怒，双眉极度下压拧紧、双眼怒睁布满红丝，鼻孔张大、脸部充血涨红、张大嘴怒吼露齿",
        "furious enraged face, brows fiercely lowered, wide bloodshot eyes, flared nostrils, flushed red face, mouth open in rage",
        NEG_ANGER_FIERCE,
        "强AU4+AU5怒睁+AU9皱鼻+AU25/26张口露齿怒吼",
        "面颊明显涨红、眉峰严厉斜压，鼻翼张大、双唇拉开怒吼露齿且颈部肌肉紧绷",
    ),
    "craft_expr_039": (
        "咬牙切齿，双侧咬肌明显鼓起紧绷，嘴角向后绷拉微裂露出紧咬在一起的上下牙齿，眉宇深锁",
        "gritting teeth in suppressed rage, visibly clenched masseter jaw muscles, lips pulled tight showing clenched teeth, furrowed brows",
        NEG_ANGER_FIERCE,
        "AU4压眉+AU20拉紧唇角+咬紧牙关鼓起咬肌",
        "下颌咬肌紧绷凸显，嘴唇向两侧拉紧露出一排紧咬的上下齿，眼神压抑而充满火药味",
    ),
    "craft_expr_040": (
        "烦躁，双唇紧抿成紧绷细线、眉间轻微烦乱皱起，眼球轻微向斜上方偏转透出强烈不耐",
        "annoyed irritated face, lips pressed into a tight flat line, slight brow tension, eyes rolling subtly upward",
        NEG_ANGER_FIERCE,
        "AU24紧压双唇+轻AU4皱眉+眼球上偏斜视",
        "眉头微皱显出不耐烦，眼神向上方微翻斜睨，双唇抿紧并嘴角微微向下拉紧",
    ),
    "craft_expr_041": (
        "冷酷，面部线条刀刻般紧绷冷硬，双眉平压、眼神冰寒无波，双唇闭合严密、下颌轮廓刚硬",
        "cold ruthless stare, stern rigid facial structure, flat lowered brows, icy unblinking eyes, firmly closed mouth, set jaw",
        NEG_NO_BRIGHT_SMILE,
        "低眉AU4+冷硬AU24闭唇+零笑意冰冷直视",
        "全脸去除任何亲和与笑意弧度：眉脊平压、双唇坚定闭合平直、眼神如冰般冷峻定视",
    ),
    "craft_expr_042": (
        "怒吼，嘴巴大张呈现爆发性呼喊口型，鼻翼扩张、面颊肌肉全力向两侧紧拉，双眉倒竖目露凶光",
        "fierce yelling, mouth wide open shouting aggressively, flared nostrils, tense pulled cheeks, fiercely angled brows",
        NEG_ANGER_FIERCE,
        "AU4倒竖压眉+AU26/27极大张颌吼叫+AU10提上唇",
        "下颌大幅度张开做猛烈呼喊状露出牙齿与口腔，眉梢下压、面颊及颈侧青筋肌理紧绷",
    ),
    "craft_expr_043": (
        "发脾气，双眉下压鼓起赌气神情，双唇倔强向前撅起同时下颌收紧，眼神恼怒直瞪",
        "angry tantrum pout, lowered annoyed brows, stubbornly protruding lips, tight set jaw, glaring stubbornly",
        "温柔微笑，灿烂露齿笑，怯弱胆小，呆滞麻木，五官变形",
        "AU4+AU17推下巴+AU22倔强撅嘴+直瞪眼神",
        "下巴顶起带动双唇明显生气撅起，眉间下压带闹脾气怒意，双目倔强瞪视",
    ),
    "craft_expr_044": (
        "杀气腾腾，头微低垂而额眉压出深阴影遮掩眼窝，双眼自眉弓下射出致命寒光，嘴角冷峻拉平",
        "murderous menacing glare, chin lowered slightly casting brow shadow over piercing lethal eyes, flat rigid closed mouth",
        NEG_NO_BRIGHT_SMILE,
        "低头压眉AU4+AU7紧眼睑冷光+平直紧闭唇",
        "下颌微收形成阴沉仰盯压迫视角，双眉极低形成眉眼阴影，眼神冰冷极具威胁感，双唇严密闭合",
    ),
    "craft_expr_045": (
        "气鼓鼓，双颊刻意吸气微微鼓胀、面色略红，双唇闭合向内微聚撅起，眉毛微压带娇憨怒意",
        "cute angry puffed cheeks, cheeks inflated slightly with soft flush, tight puckered closed lips, mildly lowered brows",
        "灿烂大笑，惊恐张嘴，苍白痛苦哭泣，冷酷阴沉，五官变形",
        "双颊鼓气膨起+AU22/24紧闭微撅唇+轻AU4",
        "左右脸颊明显鼓起圆润、面色带微红，双唇闭紧向前微撅，眉头轻微下压展现可爱恼怒感",
    ),
})

UPGRADES.update({
    "craft_expr_046": (
        "凶狠，鼻梁上方横皱起、上唇向斜上方狠狠撩起露出犬齿，双眉倒竖紧锁、眼神具强烈攻击性",
        "fierce predatory snarl, wrinkled nose bridge, upper lip curled upward baring teeth, sharply angled lowered brows",
        NEG_ANGER_FIERCE,
        "AU9皱鼻+AU10提上唇露齿+AU4倒压眉+AU7收紧眼睑",
        "上唇明显掀提露出牙关带掠食感，鼻根紧皱出横纹，眉梢下压如利刃、双目凶戾紧盯",
    ),
    "craft_expr_047": (
        "不耐烦，视线冷淡斜睨向画外一侧，眉心微微蹙紧、双唇闭合向左或右轻撇叹息，神色焦躁",
        "impatient annoyed look, eyes glancing sideways off-camera, mildly knitted brows, tight pursed lips in exasperation",
        NEG_ANGER_FIERCE,
        "侧睨斜视+轻AU4+AU24紧唇微偏",
        "眼球明显转向一侧不愿正视，眉心微拧且嘴唇紧抿微微鼓气叹息，透露强烈敷衍与催促感",
    ),
    "craft_expr_048": (
        "嫉妒，下眼睑紧收眯成狭长细缝斜视目标，双眉隐约下压，嘴角紧绷微撇满含怨怼算计",
        "jealous resentful stare, narrowed squinting eyes glancing sidelong, slightly lowered brows, tense flat mouth",
        NEG_NO_BRIGHT_SMILE,
        "AU7收紧眯眼+侧向审视目光+AU14/15收紧嘴角",
        "眼神带着阴暗醋意斜向锁定目标、眼睑收窄眯起，嘴唇微抿且一侧略显僵硬下沉",
    ),
    "craft_expr_049": (
        "挑衅，下巴傲慢地微微抬高，一侧眉梢挑起，双眼带轻蔑直逼镜头，单侧嘴角挂着挑衅冷翘",
        "provocative challenging look, chin tilted arrogantly high, one brow raised, bold defiant eyes, one-sided taunting smirk",
        NEG_NO_BRIGHT_SMILE,
        "抬下颌+单侧AU2挑眉+单侧AU12/14冷挑嘴角",
        "昂起下颌显露桀骜挑战姿态，一侧眉毛轻挑，闭唇而单侧嘴角带挑衅意味轻勾",
    ),
    "craft_expr_050": (
        "愠怒，沉重浓眉低垂下压遮盖眼窝，视线阴沉冷冷盯着前方，双唇紧压下垂显出深沉压抑怒气",
        "sullen brooding anger, heavy lowered brows shadowing dark resentful eyes, tightly pressed downturned mouth",
        NEG_ANGER_FIERCE,
        "持续AU4低压眉+AU15/24紧闭下压双唇+阴郁目光",
        "眉骨低沉压暗眼神，脸部静止却紧绷，双唇闭严微向下沉压出憋闷沉重怒意",
    ),
    "craft_expr_051": (
        "震惊，双眉极度高高挑起拉出抬头纹，双眼完全圆睁露出四周眼白，下颌骤然下垂嘴巴大张",
        "utterly shocked, brows raised high wrinkling forehead, eyes stretched wide showing sclera, jaw dropped wide open",
        NEG_FEAR_SHOCK,
        "AU1+AU2极高抬眉+AU5睁大眼+AU26/27下颌骤降张口",
        "眉毛高高拱起、双眼最大限度睁圆，下巴瞬间掉落使嘴巴张呈O形僵住",
    ),
    "craft_expr_052": (
        "睁大双眼，上下眼睑充分撑开露出完整虹膜与更多眼白，眉毛微抬，双唇微启屏息惊叹",
        "wide-eyed amazement, upper and lower eyelids stretched wide revealing full iris and extra sclera, slightly parted lips",
        "半闭眼困倦，眯眼算计，咬牙愤怒，愁眉苦脸，五官变形",
        "强AU5上睑高提+AU1/2抬眉+AU25微张唇",
        "上下眼皮充分打开形成明亮惊奇大眼，眉弓随之微扬，嘴唇轻轻张开一丝显出惊讶好奇",
    ),
    "craft_expr_053": (
        "倒吸凉气，双眉猛然高挑、双眼骤睁，双唇突然张圆呈急促吸气口型，单手下意识掩在唇边",
        "gasping in shock, brows shot upward, wide startled eyes, mouth rounded in sudden sharp inhale with hand raised near lips",
        NEG_FEAR_SHOCK,
        "AU1+AU2+AU5骤睁+AU26倒吸气圆口+手部遮唇动作",
        "眼睛陡然睁大、眉峰上扬，嘴巴张开做猛然倒抽一口冷气之势，手指可轻护在唇前增强瞬间感",
    ),
    "craft_expr_054": (
        "惊恐，脸色霎时失血苍白，双眉内端上拉紧蹙成八字，双眼因极度害怕圆睁、嘴唇微张发颤",
        "terrified horrified expression, drained pale complexion, inner brows pulled up and tight, wide fearful eyes, trembling open lips",
        NEG_FEAR_SHOCK,
        "AU1+AU2+AU4恐惧眉+AU5圆睁+AU20横向拉紧颤唇",
        "脸色惨白、眉毛紧张斜聚上拉，眼睛大睁透出惊骇，嘴角向耳侧恐惧抽拉微颤",
    ),
    "craft_expr_055": (
        "害怕，身体与头部微微后缩躲闪，双眉微蹙担忧、双眼睁大闪烁不安环顾，双唇紧抿或微张",
        "scared timid look, head and shoulders shrinking slightly back, worried furrowed brows, wide darting eyes, tense lips",
        NEG_FEAR_SHOCK,
        "头部后退缩颈+AU1+AU4+AU5警觉睁眼+躲闪视线",
        "下颌微收头颈轻微向后退避，内眉紧张拧起，眼神惊惶微偏寻找退路",
    ),
    "craft_expr_056": (
        "呆滞，瞬间如被定身般完全僵住，双眼圆睁直愣愣盯着正前方不眨动，嘴巴微开失去反应",
        "dumbfounded frozen stare, completely immobilized face, wide unblinking eyes staring straight ahead, slack slightly open mouth",
        "灵动眨眼微笑，开怀大笑，凶狠怒吼，柔和惬意，五官变形",
        "AU5定格圆睁+AU25僵硬微张口+全身零微动",
        "全脸如同按下暂停键僵在震惊瞬间，双眼直视固定不动，嘴唇微微张开无力合拢",
    ),
    "craft_expr_057": (
        "恍然大悟，双眉骤然高扬舒展，双眼瞬间放亮聚焦，嘴巴略微张开一丝仿佛刚喊出“原来如此”",
        "epiphany realization look, brows lifted high abruptly, eyes suddenly brightened and focused, mouth slightly parted in clarity",
        "迷茫困惑皱眉，昏昏欲睡半闭眼，悲伤低头，愤怒怒视，五官变形",
        "AU1/2瞬时抬眉+AU5亮眼聚焦+AU25启唇",
        "双眉明显抬高、眼神由迷茫转为顿悟般清明聚焦，嘴唇微开透出突然想通的瞬间神采",
    ),
    "craft_expr_058": (
        "受惊吓，肩颈受惊微耸畏缩、头部轻偏回缩，双眼猛地睁大、双眉突然一跳高扬，嘴微惊张",
        "abruptly startled expression, shoulders flinching upward, head recoiling slightly, eyes snapped wide, mouth jarred open",
        NEG_FEAR_SHOCK,
        "瞬间AU5+AU1/2惊跳抬眉+缩肩畏缩+AU26惊张口",
        "呈现突发受惊吓的瞬间反应：双肩微耸后躲、眼皮猛然撑大、嘴唇受惊张开",
    ),
    "craft_expr_059": (
        "惊奇，眼眸饱满睁大闪烁赞叹光泽，双眉温和上扬，双唇微启流露由衷惊叹与敬畏",
        "awe-struck marvelling expression, bright wide eyes sparkling with wonder, softly lifted brows, gently parted lips",
        "厌恶皱鼻，冷漠鄙视，愤怒咬牙，绝望呆滞，五官变形",
        "AU5清亮大眼+柔AU1/2扬眉+AU25赞叹微启唇",
        "双眼清澈睁大映着明显高光，眉弓温柔扬起而非惊恐紧皱，双唇自然轻启显出由衷赞叹",
    ),
    "craft_expr_060": (
        "不可思议，内眉怀疑微蹙同时上眼睑撑大露出错愕眼神，双唇微张或微歪显出难以置信神色",
        "disbelieving expression, brows furrowed skeptically while upper lids open wide in astonishment, lips slightly parted",
        "平静理所当然微笑，开怀大笑，温顺闭眼，五官变形",
        "AU4微蹙+AU5错愕睁大眼+AU25不可置信微张唇",
        "一边挑蹙双眉表示怀疑、一边睁大眼睛显露震惊错愕，嘴角微斜张开呈难以置信神态",
    ),
    "craft_expr_061": (
        "恐慌，呼吸急促胸口起伏、额头鬓角微渗冷汗，瞳孔骤缩目光左右急扫惊惶，嘴唇张开喘气",
        "panicking expression, breathless parted mouth, light sweat sheen on forehead, widened frantic eyes darting anxiously",
        NEG_FEAR_SHOCK,
        "AU1+2+4+5全面惊慌+AU20拉紧嘴角急喘+冷汗光泽",
        "额际带微弱汗光、双眼睁大充满焦虑急躁感并略偏移视，双唇微张急促呼吸显露失控慌乱",
    ),
    "craft_expr_062": (
        "极度恐惧，面部所有肌腱紧张拉扯，脖颈暴出筋络，双眼极度圆睁、嘴唇恐怖地大张却无声惊叫",
        "extreme hair-raising terror, taut neck tendons, eyes stretched maximally wide, mouth open wide in a silent horrified scream",
        NEG_FEAR_SHOCK,
        "极限AU1+2+4+5+AU20横扯+AU27极大张颌+颈肌绷紧",
        "面容紧绷到极致、双眼最大限度圆睁露出明显眼白，嘴巴大张下唇下拉呈无声惊骇状态",
    ),
    "craft_expr_063": (
        "屏住呼吸，双唇紧抿成一条紧张直线、脸颊微绷屏气凝神，双眼微睁直盯险境纹丝不动",
        "holding breath in fear, lips pressed tight in tense stillness, stiffened cheeks, wide watchful unblinking eyes",
        "轻松微笑，打哈欠张大嘴，开怀大笑，松弛惬意，五官变形",
        "AU24严密紧闭屏气唇+AU5警觉凝视+面部静态紧绷",
        "嘴唇紧闭憋住呼吸、鼻翼和嘴周肌肉保持绝对静止紧绷，双眼高度警觉微睁不敢移开",
    ),
    "craft_expr_064": (
        "惶恐不安，眼神频繁微颤显出极度忐忑焦虑，内眉紧蹙，指尖轻抵下唇或牙齿不安轻咬唇角",
        "apprehensive anxious look, restless flickering eyes, knitted inner brows, fingers or teeth nervously pressing against lower lip",
        "淡定自信微笑，开怀大笑，傲慢俯视，昏睡闭眼，五官变形",
        "AU1+AU4焦灼眉+AU24/手部咬唇焦虑动作+不安目光",
        "眉头不安拧起、目光游移不定透出忐忑焦灼，唇部紧咬或手部轻触唇边加强神经质紧张感",
    ),
    "craft_expr_065": (
        "目瞪口呆，整张下颌愕然直落大张、呈彻底哑口无言状，双眼极度睁圆、眉毛高高拱起僵住",
        "gobsmacked speechless face, jaw completely dropped agape, eyes stretched perfectly round, eyebrows arched high",
        NEG_FEAR_SHOCK,
        "AU1+AU2+AU5极限惊愕+AU27大张口定格",
        "眉毛抬到最高点、双眼完全圆睁定格，整个下巴大幅度坠下张大嘴呈彻底说不出话的震撼态",
    ),
    "craft_expr_066": (
        "翻白眼，头微歪而双瞳戏剧性地明显向上方及斜上角翻起露出下缘眼白，双唇微抿满脸无语",
        "dramatic eye roll, pupils rolled clearly upward toward upper eyelids showing lower sclera, tight unamused pressed lips",
        "专注温柔直视，开心微笑，惊恐睁大黑眼珠，五官变形",
        "眼球极致上翻+AU24无语紧抿唇+微歪头",
        "黑眼珠大幅度向上翻吊至上眼睑边缘露出清晰下眼白，双唇闭紧微抿呈极度无语耐烦神情",
    ),
    "craft_expr_067": (
        "嫌弃，鼻梁明显向上抽皱出细纹，上唇向外上方微卷翻起、头微微向后缩偏，眼神鄙夷躲避",
        "disgusted expression, nose bridge crinkled upward, upper lip curled in distaste, head recoiling slightly back",
        NEG_NO_BRIGHT_SMILE,
        "强AU9皱鼻+AU10上唇翻卷+头部微后撤避让",
        "鼻翼与鼻梁皱起横纹，上唇嫌恶地向斜上方翻卷，头部微向后倾斜拉开距离避开前方",
    ),
    "craft_expr_068": (
        "轻蔑，下巴高抬而眼睑半垂居高临下俯视，嘴角不对称地向单侧收紧嘲弄撇起，冷酷无笑意",
        "contemptuous disdainful look, chin tilted up with half-lidded downward gaze, one mouth corner pulled tight asymmetrically",
        NEG_NO_BRIGHT_SMILE,
        "强单侧AU14紧缩嘴角+抬颌俯视+AU7眼睑微垂",
        "仰头微垂眼皮从上方俯睨镜头，仅单侧嘴角向侧方紧缩微挑或撇下，全脸绝无丝毫友好笑意",
    ),
    "craft_expr_069": (
        "鄙视，上眼皮冷淡半盖露出锋利斜视，鼻翼轻哼般微张，嘴角极度不屑地向一侧下方斜勾",
        "despising look of utter scorn, cold half-hooded sidelong gaze, slight nostril flare, scornful asymmetric curl of mouth",
        NEG_NO_BRIGHT_SMILE,
        "单侧AU14+AU9微皱鼻+AU7半垂眼皮斜睨",
        "目光如看低劣物般冷冷斜睨、眼皮微盖显露强烈优越感，单侧嘴角带讥讽弧度冷硬收紧",
    ),
    "craft_expr_070": (
        "撇嘴，双侧嘴角明显向斜下方拉撇、下唇微向外翻拱起，眉毛平压或微蹙呈极度不屑神态",
        "curling lips downward in dismissal, mouth corners pulled sharply down, lower lip pushed slightly out, dismissive gaze",
        NEG_NO_BRIGHT_SMILE,
        "AU15明显下拉嘴角+AU17推下唇微拱+平淡冷眼",
        "关闭一切笑弧，双侧嘴角大幅向下方撇弯且下唇微微向外凸起，眼神凉薄不以为然",
    ),
    "craft_expr_071": (
        "作呕，双眉痛苦皱紧、眼睑紧闭或狠眯，鼻梁剧烈抽皱，张嘴作呕干呕状舌根微缩面色发青",
        "gagging nauseous expression, brows scrunched painfully, eyes tightly squinted, nose crinkled, mouth open retching",
        "微笑开心，陶醉享受，高傲冷笑，平静淡然，五官变形",
        "AU9+AU10强厌恶+AU4/7紧挤眼+AU26作呕张口",
        "五官向鼻梁中线剧烈挤皱，鼻子皱缩、双眼紧眯、嘴巴张开呈强烈恶心反胃状态",
    ),
    "craft_expr_072": (
        "傲慢，高高扬起下颌以至鼻孔微露，眼睑半阖斜从上方俯视下方目标，双唇紧闭冷冷一字",
        "arrogant haughty expression, chin held high with head tilted back, half-lidded eyes looking down the nose, flat closed lips",
        "谦卑温和微笑，楚楚可怜，灿烂大笑，惊慌失措，五官变形",
        "仰头抬高下巴+半垂眼睑向下俯视+AU24平直冷唇",
        "头部微微后仰抬高下巴、目光从半垂的眼睑下方斜睨而来，双唇水平冷漠闭合绝不露笑",
    ),
    "craft_expr_073": (
        "冷漠，整张脸冰冷毫无表情波澜，上眼睑平静略垂、眼神空冷彻底毫无兴趣，双唇闭合平直",
        "apathetic dead-cold stare, completely emotionless frozen face, slightly heavy eyelids showing zero interest, flat closed mouth",
        NEG_NO_BRIGHT_SMILE,
        "零表情AU+半松弛微垂上睑+冰冷无波直视+平直唇",
        "彻底清除任何微表情波动：眉眼完全松平、瞳孔冷漠无光采、双唇自然闭合不带任何扬角",
    ),
})

UPGRADES.update({
    "craft_expr_074": (
        "嘲讽，仅一侧眉梢明显斜挑起、目光犀利带讥讽，嘴角极浅地偏斜冷勾成半边歪弧不露齿",
        "sarcastic look, one eyebrow raised skeptically, sharp knowing eyes, subtle crooked half-smirk without teeth",
        NEG_NO_BRIGHT_SMILE,
        "单侧AU2挑眉+单侧AU14/12不对称斜勾，不露齿",
        "左或右单侧眉毛高挑配锐利审视眼神，双唇紧闭仅同一侧嘴角微微歪勾，不露牙齿亦不笑眼",
    ),
    "craft_expr_075": (
        "不悦，眉心沉严微蹙、目光阴冷直视，双唇紧抿成平直线或微往下扯，全脸散发浓重不满气场",
        "firmly displeased look, dark serious frown, heavy cold stare, tight downturned lips, zero amusement",
        NEG_NO_BRIGHT_SMILE,
        "AU4紧眉+AU15/24紧抿微垂双唇+直盯不悦目光",
        "双眉严厉向内微压、眼神毫不妥协，嘴角向下沉紧闭合绝不带半点笑意",
    ),
    "craft_expr_076": (
        "沉思，目光微微向下或斜向远方失焦沉入思绪，眉间微蹙出一道浅竖纹，双唇自然安静闭合",
        "deeply pensive look, eyes gazing slightly down and away lost in thought, faint brow furrow, calm closed lips",
        NEG_THINK_MICRO,
        "轻微AU4沉思纹+斜下方远眺聚焦视线+闭合平唇",
        "视线偏离镜头投向斜下方沉思，眉心略聚一丝专注思考纹，唇部自然闭合并完全静止",
    ),
    "craft_expr_077": (
        "歪头，头颈好奇地向一侧轻歪约15度，眼睛微微睁亮聚焦目标，嘴角轻抿或微张透出探究感",
        "curious head tilt, head tilted about 15 degrees to one side, bright inquisitive eyes, slightly parted or soft closed lips",
        "凶狠怒视，僵硬正立冷漠，恐怖惊叫，五官变形",
        "头颈侧倾15度+AU5温和好奇睁眼+微松唇",
        "保留原始脸型同时将头部自然向一侧轻斜，双眼专注清亮透出好奇问询感，唇角柔和微收",
    ),
    "craft_expr_078": (
        "单挑眉，严格仅抬高一侧外眉梢而另一侧保持平压，目光带着强烈审视与质疑，双唇平直抿紧",
        "raising one eyebrow sharply in skepticism, only one outer brow arched high while the other stays flat, questioning gaze, closed lips",
        "双眉对称柔和，露齿大笑，痛苦嚎哭，五官变形",
        "单侧AU2高挑眉+对侧眉平压+审视目光+AU24闭唇",
        "清晰拉开左右眉毛高度差：一侧眉毛高挑如钩、对侧眉毛微压平稳，眼神怀疑而嘴唇平闭",
    ),
    "craft_expr_079": (
        "眯眼，上下眼睑尤其是下眼睑明显收紧眯成狭长细缝锐利打量，眉头微聚、嘴唇平抿带算计感",
        "suspicious squinting gaze, narrowed upper and lower eyelids scrutinizing closely, subtly knitted brows, tight flat lips",
        "笑眼弯月露齿笑，呆滞睁大眼，昏睡闭眼，五官变形",
        "强AU7下眼睑绷紧上提+微AU4+AU24平抿唇",
        "仅因怀疑审视而收窄眼裂使眼睛眯成细线（无苹果肌上抬与笑纹），眉头微压、嘴唇闭合平直",
    ),
    "craft_expr_080": (
        "发呆，目光彻底散焦失神仿佛穿过前方空气，双眼微睁却长时间定格发直，唇缝松弛微开",
        "spaced out daydreaming stare, completely unfocused glazed eyes looking past everything, slack relaxed lips slightly parted",
        "锐利专注凝视，灿烂露齿笑，咬牙切齿怒视，五官变形",
        "完全放松眉眼+散焦空洞眼神+微张松弛下唇",
        "五官彻底放空松弛，眼神失焦茫然不聚焦任何物体，嘴唇轻微张开一丝呈出神发呆状态",
    ),
    "craft_expr_081": (
        "专注，眉心微沉聚合使眼窝深邃聚神，瞳孔犀利稳如磐石死盯目标，双唇紧闭线条利落坚定",
        "intensely focused expression, subtly lowered concentrated brows, razor-sharp unwavering eyes locked on target, firm closed lips",
        "涣散发呆眼神，嬉皮笑脸露齿笑，惊慌逃避视线，五官变形",
        "轻AU4集中注意力+AU7微收下睑+锐利稳定凝视+AU24",
        "眉弓微沉聚拢目光、双眼极为锐利且绝不飘忽，面部其余肌肉稳定收紧，双唇干净闭合",
    ),
    "craft_expr_082": (
        "困惑，双眉拧结成微乱八字纹，眼神略微斜上或游移搜寻答案，双唇紧抿或一侧轻微嘟起不解",
        "heavily confused look, brows scrunched together in puzzlement, searching eyes, lips slightly pursed to one side",
        "笃定傲慢冷笑，开怀大笑，杀气怒视，五官变形",
        "AU1+AU4不对称困惑拧眉+微微偏头+撇紧微嘟唇",
        "眉头明显拧成不解褶皱、视线略向一旁游移思索，嘴唇轻抿微歪透出抓耳挠腮的疑惑态",
    ),
    "craft_expr_083": (
        "咬嘴唇，上排牙齿轻咬住微内收的下唇中央或一侧，唇部轻微受压发红，眼神紧张又含微诱感",
        "biting lower lip gently, upper teeth lightly pressing into lower lip, slightly tense chin, nervous alluring gaze",
        "张嘴大笑，打哈欠大张口，愤怒咆哮，面无表情，五官变形",
        "AU28下唇内卷轻咬+上齿轻抵下唇+微紧下颌",
        "保持上排门牙轻咬住饱满下唇的细腻口部姿态，嘴周肌肉微绷、下巴微提，眼神专注微颤",
    ),
    "craft_expr_084": (
        "舔嘴唇，双唇微启且舌尖轻巧掠过上唇或嘴角，眼睑微收眼神聚焦透出期待或微妙侵略感",
        "slowly licking lips, slightly parted mouth with tip of tongue gliding across lip corner, focused intense predatory gaze",
        "紧闭嘴唇呆滞，灿烂露齿笑，哭泣哀伤，五官变形",
        "AU25微张唇+舌尖轻触唇缘+锐利聚焦眼神",
        "嘴唇微张、一截自然湿润舌尖轻轻舔过一侧嘴唇边缘，眉眼专注定神毫无滑稽夸张",
    ),
    "craft_expr_085": (
        "嘟嘴，双唇刻意闭合向前凸起成圆润饱满小嘟嘴，脸颊微收，双眼圆亮微睁带俏皮撒娇感",
        "playful pouting lips, lips pushed softly forward in a cute rounded pout, bright wide eyes, cheeky charming look",
        "咧嘴露齿大笑，咬牙切齿怒吼，冷酷扁平唇，五官变形",
        "AU22双唇前凸聚拢+圆亮眼神+柔润面颊",
        "上下嘴唇向前自然嘟起呈可爱立体弧度，眼眸明亮灵动带几分娇俏撒娇神气",
    ),
    "craft_expr_086": (
        "打哈欠，上下颌极大张开吸气使嘴呈竖椭圆形，眼皮沉重半闭挤出困倦泪光，脸颊随之拉长",
        "yawning widely, jaw dropped open in deep sleepy inhale, heavy half-closed watery eyes, stretched cheek muscles",
        "神采奕奕大笑，紧闭双唇屏息，愤怒皱眉怒视，五官变形",
        "AU27极度张颌+AU41/43困倦半闭挤眼+湿润眼角",
        "下巴大幅度垂直张开做深度打哈欠状，双眼疲惫地微闭半眯甚至眼角微湿",
    ),
    "craft_expr_087": (
        "咽口水，双唇紧抿下颌轻微收紧微抬，喉结或颈部前侧呈明显吞咽收缩紧张感，眼神微闪忐忑",
        "nervously swallowing hard, firmly pressed lips, tense throat and jawline mid-swallow, anxious darting eyes",
        "张嘴大笑，放松惬意，傲慢仰头俯视，五官变形",
        "AU24紧抿闭唇+颈喉紧张吞咽线条+微扩惶恐瞳孔",
        "嘴唇完全紧闭绷直、下颌与喉部线条明显微紧呈艰难吞咽感，目光闪现局促紧张",
    ),
    "craft_expr_088": (
        "深呼吸，双目轻缓闭合平复心绪，鼻翼微微扩张深吸气息，紧蹙的眉宇随呼吸舒展开，双唇柔合",
        "taking a calming deep breath, eyes gently closed, slightly flared nostrils inhaling deeply, relaxed brow, softly closed lips",
        "惊恐圆睁双眼，张嘴咆哮，狡黠嘲笑，五官变形",
        "AU43柔和闭眼+鼻翼微扩吸气+眉心舒展+放松闭唇",
        "双眼安宁轻闭、双眉松展开，鼻翼略张吸气并嘴唇自然闭合，呈现极力平复心绪的瞬间",
    ),
    "craft_expr_089": (
        "眼角抽搐，一侧下眼睑与外眼角肌肉明显不自觉紧绷微抽，咬肌紧扣压抑极限压力与狂怒",
        "subtle eye twitch under extreme stress, visibly tensed spasming lower eyelid on one side, clenched jaw suppressing rage",
        "轻松愉悦微笑，开怀大笑，松弛昏睡，五官变形",
        "单侧AU7微痉挛收紧+咬肌紧绷+压抑紧抿直唇",
        "保持整张脸极度克制紧绷，一侧外眼角与下眼皮显现细微肌肉抽紧纹，下颌咬紧强压怒火",
    ),
    "craft_expr_090": (
        "吐舌头，一侧单眼俏皮轻眨或双眼灵动睁亮，双唇微开伸出一段小巧舌尖透出调皮捣蛋感",
        "sticking out tongue playfully, cheeky sparkling eyes or slight wink, parted lips with tip of tongue poking out",
        "严肃冷酷闭唇，悲伤落泪，恐怖惊骇，五官变形",
        "AU25微张唇+舌尖俏皮伸出+灵动眉眼或单眼AU46",
        "嘴巴自然微张并向外轻吐出一小截粉润舌尖，眉眼灵动微弯透出毫无恶意的小捣蛋俏皮感",
    ),
    "craft_expr_091": (
        "抛媚眼，单只眼睛妩媚闭合微弯，另一只眼含笑电眼直望镜头，嘴角柔和勾起一抹迷人魅力笑意",
        "flirty seductive wink, one eye closed gracefully while the other gazes alluringly, charming warm closed-lip smile",
        "愤怒狰狞，痛苦闭眼哭泣，呆滞木讷面无表情，五官变形",
        "单侧AU46柔眨+电眼聚焦+AU12迷人浅笑",
        "一只眼睛柔和闭上呈抛媚眼状、另一只眼波流转凝望镜头，嘴角含蓄迷人上翘",
    ),
    "craft_expr_092": (
        "飞吻，双唇温柔向前轻嘟呈微吻状，手指轻抬至唇畔做出优雅送出吻别姿态，眼含深情笑意",
        "blowing a kiss, softly puckered lips with fingers poised gracefully near mouth, affectionate radiant eyes",
        "冷漠厌恶，咬牙切齿，哭泣痛苦，僵硬木然，五官变形",
        "AU22轻嘟吻唇+手部轻托送吻+温柔含情眉眼",
        "双唇轻柔向前聚拢成甜美飞吻口型，手指优雅举近唇边送出，双眼含着温情笑意",
    ),
    "craft_expr_093": (
        "脸红，双颊与鼻尖浮现大片明显嫣红羞晕，眼神害羞微偏躲闪，双唇轻抿含羞带怯微局促",
        "heavily blushing face, pronounced crimson flush across cheeks and nose bridge, shy averted eyes, delicately pressed lips",
        "面无血色惨白，凶神恶煞，冷酷无情，大张嘴狂笑，五官变形",
        "面颊与鼻梁明显潮红+羞赧偏避视线+轻抿羞怯唇",
        "双颊至耳尖泛起浓重真实红晕，眼神羞涩不敢直视镜头而微微偏开，嘴唇微抿带窘迫可爱感",
    ),
    "craft_expr_094": (
        "迷离，上眼睑沉重慵懒半阖至瞳孔上缘、目光迷蒙湿润微醺，双唇柔润微启透出极致松弛性感",
        "alluring bedroom eyes, heavy half-lidded languid gaze, glossy softly parted lips, relaxed sensual expression",
        "惊恐圆睁双眼，卡通呆萌大笑，咬牙怒吼，五官变形",
        "AU41半垂慵懒眼睑+迷蒙定格眼神+AU25微启柔唇",
        "上眼皮慵懒半垂遮住三分之一黑眼珠、眼波略带朦胧雾气，嘴唇自然轻微分开透出松弛撩人感",
    ),
    "craft_expr_095": (
        "含情脉脉，双眼水润清澈极其温柔深情地直望对象，眉宇松软，双唇轻合泛起极尽温存浅笑",
        "deeply loving tender gaze, soft luminous eyes overflowing with warmth and affection, gentle relaxed smile",
        "冷漠冰冷斜视，凶狠怒视，夸张露齿大笑，嫌弃皱鼻，五官变形",
        "柔和水光眼神+放松舒展眉眼+极柔AU12闭合浅笑",
        "眼睛充满细腻深情温柔注视、眉心完全柔和舒展，双唇轻柔闭合带着一抹沉静宠爱浅弧",
    ),
    "craft_expr_096": (
        "病娇，瞳孔微缩却眼白略显亢奋睁大直勾勾锁死目标，双颊微红而嘴唇扯出一抹偏执诡异甜笑",
        "yandere obsessive look, wide unblinking eyes with fixed intense pupils, flushed cheeks, eerie unsettlingly sweet smile",
        "正常柔和自然微笑，悲伤退缩落泪，困倦打哈欠，五官变形",
        "AU5亢奋圆睁定视+强对比AU12偏执微颤笑+不眨眼直视",
        "双眼极度专注不眨眼地死死盯住镜头透出病态狂热执念，唇角却扬起甜美却令人微寒的诡笑",
    ),
    "craft_expr_097": (
        "傲娇，双颊带着几分倔强红晕却刻意扭脸将视线傲气移向一旁，双唇微撅带一丝假装不满的娇怒",
        "tsundere look, flushed cheeks turning face slightly aside with averted proud glance, stubbornly pouting closed lips",
        "温柔顺从微笑，嚎啕大哭，恐怖惊慌，冷酷麻木，五官变形",
        "侧转偏头避视线+双颊红晕+AU22倔强微撅唇+轻AU4",
        "脸颊微红同时略微偏转下颌移开视线装作不理人，嘴唇轻轻向前撅起显露口嫌体正直娇态",
    ),
    "craft_expr_098": (
        "微醺，双颊与鼻梁泛起温热微醉潮红，眼睑微沉眼神略显松弛迷糊，嘴角挂着慵懒柔暖浅笑",
        "tipsy warm expression, flushed cheeks and nose from light wine, relaxed heavy-lidded soft eyes, languid gentle smile",
        "清醒锐利怒视，惊恐惨白，苦大仇深哭泣，五官变形",
        "微醉面颊潮红+AU41微沉松弛眼睑+柔和AU12微笑",
        "脸色红润暖和、双眼因酒意微醺而带柔光微沉，唇角放松自然轻弯呈慵懒舒适惬意神态",
    ),
    "craft_expr_099": (
        "沉醉，双目微仰轻轻闭起享受般眉峰微扬舒展，双唇轻启透出一丝忘我愉悦的叹息",
        "intoxicated in pure bliss, eyes softly closed, head tilted slightly back with relaxed raised brows and parted lips",
        "惊恐瞪眼，厌恶皱鼻，咬牙愤怒，冷漠呆滞，五官变形",
        "AU43安然闭眼+头微后仰+放松舒展眉眼+AU25轻启唇",
        "头微微仰起闭上双眼沉浸在美妙感受中，眉眼与两颊无比松弛安详，嘴唇轻启呈陶醉叹息",
    ),
    "craft_expr_100": (
        "坚定，眉骨微沉刚毅、双眼如炬毫不动摇地直视前方，下颌咬肌清晰收紧而双唇水平稳闭",
        "determined resolute expression, firm lowered brows, unwavering fierce focused eyes, set clenched jawline, straight closed lips",
        NEG_NO_BRIGHT_SMILE,
        "AU4坚定微压眉+锐利直视+下颌线紧绷+AU24平闭唇",
        "眼神锐利清澈毫不闪烁直视正前方，下颌线条清晰紧实，双唇稳固闭合毫不露笑显露毅然决心",
    ),
    "craft_expr_101": (
        "王者凝视，下巴微抬稳重居中、眼睑略微沉稳半垂俯视众生，眼神深邃极具压迫威严，唇线平直肃穆",
        "royal commanding gaze, subtly elevated chin with calm half-hooded eyes looking down with supreme authority, flat solemn lips",
        NEG_NO_BRIGHT_SMILE,
        "稳重微扬下颌+威严半垂眼皮俯视+绝对平静AU24直唇",
        "全脸去尽浮躁与讨好笑意：端正昂颌从容俯视镜头，双眼沉静自带压迫权威气场，嘴唇平直肃穆",
    ),
})


def main() -> int:
    with open(CATALOG_PATH, "r", encoding="utf-8") as f:
        doc = json.load(f)

    items = doc.get("items", [])
    expr_count = 0
    for it in items:
        if it.get("domain") != "expression":
            continue
        expr_count += 1
        iid = it["id"]
        if iid not in UPGRADES:
            raise KeyError(f"缺少词条升级定义: {iid}")
        p_zh, p_en, neg, au, visual_edit = UPGRADES[iid]

        meta = it.get("meta")
        if not isinstance(meta, dict):
            meta = {}
        # 保留历史旧 prompt_zh，用于“一键复用参数”精准反查（避免重复覆写）
        old_zh = str(it.get("prompt_zh") or "").strip()
        if old_zh and not meta.get("legacy_prompt_zh") and old_zh != p_zh:
            meta["legacy_prompt_zh"] = old_zh

        if iid == "craft_expr_101":
            summary = str(it.get("summary") or "")
            dirty_idx = summary.find(" 这一部分解决")
            if dirty_idx > 0:
                it["summary"] = summary[:dirty_idx].strip()

        it["prompt_zh"] = p_zh
        it["prompt_en"] = p_en
        it["negative_prompt"] = neg
        meta["catalog_revision"] = "expr_facs_v2"
        meta["f_action_units"] = au
        meta["visual_edit_zh"] = visual_edit
        meta["conflict_negative_zh"] = neg
        it["meta"] = meta

    if expr_count != 101 or len(UPGRADES) != 101:
        raise ValueError(f"表情条目数量不匹配: json={expr_count}, upgrades={len(UPGRADES)}")

    with open(CATALOG_PATH, "w", encoding="utf-8") as f:
        json.dump(doc, f, ensure_ascii=False, indent=2)

    # 二次回读断言校验
    with open(CATALOG_PATH, "r", encoding="utf-8") as f:
        check = json.load(f)
    from collections import Counter
    doms = Counter(x.get("domain") for x in check["items"])
    assert len(check["items"]) == 845, f"总条目异常: {len(check['items'])}"
    assert doms["expression"] == 101, f"expression 数量异常: {doms['expression']}"
    for x in check["items"]:
        if x.get("domain") != "expression":
            continue
        assert x.get("negative_prompt") != "表情自然克制，无五官崩坏或过度夸张变形", f"存在旧版无效负向词: {x['id']}"
        m = x.get("meta") or {}
        assert m.get("catalog_revision") == "expr_facs_v2", f"缺少版本标记: {x['id']}"
        assert m.get("visual_edit_zh") and m.get("conflict_negative_zh") and m.get("f_action_units"), f"缺少FACS元数据: {x['id']}"
        if x["id"] == "craft_expr_101":
            assert "这一部分解决" not in str(x.get("summary")), "101 summary 仍含脏文本"

    print("OK: 101 条表情词库已升级为 expr_facs_v2，全量断言通过！domains=", dict(doms))
    return 0


if __name__ == "__main__":
    sys.exit(main())
