// 面板设置
interface DefaultSettings {
  /**
   * 系统title
   */
  title: string;

  /**
   * 导航栏布局
   */
  layout: string;
  /**
   * 主题颜色
   */
  themeColor: string;
  /**
   * 主题模式
   */
  theme: string;

  /**
   * 布局大小
   */
  size: string;

  /**
   * 语言
   */
  language: string;
}

const defaultSettings: DefaultSettings = {
  title: "BFT",
  layout: "left",
  themeColor: "#125E51",
  /**
   *  主题模式
   *
   * dark:暗黑模式
   * light: 明亮模式
   */
  theme: "light",
  size: "default", // default |large |small
  language: "en", // zh-cn| en
};

export default defaultSettings;
